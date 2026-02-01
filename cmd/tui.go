package cmd

import (
	"fmt"
	"io"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var tuiCmd = &cobra.Command{
	Use:   "tui",
	Short: "Launch TUI interface for watermarker",
	Long:  `Launch a terminal user interface to interactively watermark images.`,
	Run: func(cmd *cobra.Command, args []string) {
		m := initialModel()
		p := tea.NewProgram(m, tea.WithAltScreen())
		if _, err := p.Run(); err != nil {
			log.Fatal(err)
		}
	},
}

func init() {
	rootCmd.AddCommand(tuiCmd)
}

type state int

const (
	stateMenu state = iota
	stateSingleInput
	stateBulkInput
	stateFilePicker
	stateTextInput
)

type model struct {
	state         state
	prevState     state
	list          list.Model
	formList      list.Model
	textInput     textinput.Model
	currentDir    string
	browsingList  list.Model
	values        map[string]string
	currentField  string
	allowDir      bool
	status        string
}

func initialModel() model {
	items := []list.Item{
		item{title: "Watermark Single Image", desc: ""},
		item{title: "Watermark Bulk Images", desc: ""},
		item{title: "Exit", desc: ""},
	}

	l := list.New(items, itemDelegate{}, 20, 10) // Set height to show all items
	l.Title = "Watermarker TUI"

	wd, _ := os.Getwd()

	bl := list.New([]list.Item{}, itemDelegate{}, 20, 15)
	bl.Title = "Select File/Directory"

	fl := list.New([]list.Item{}, itemDelegate{}, 20, 15)
	fl.Title = "Configure Watermarking"

	ti := textinput.New()

	return model{
		state:        stateMenu,
		list:         l,
		currentDir:   wd,
		browsingList: bl,
		formList:     fl,
		textInput:    ti,
		values:       make(map[string]string),
	}
}

type item struct {
	title, desc string
}

func (i item) Title() string       { return i.title }
func (i item) Description() string { return i.desc }
func (i item) FilterValue() string { return i.title }

type itemDelegate struct{}

func (d itemDelegate) Height() int                             { return 1 }
func (d itemDelegate) Spacing() int                            { return 0 }
func (d itemDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd { return nil }
func (d itemDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	i, ok := listItem.(item)
	if !ok {
		return
	}

	var fn func(string) string
	if index == m.Index() {
		fn = func(s string) string {
			return lipgloss.NewStyle().PaddingLeft(2).Foreground(lipgloss.Color("170")).Render("> " + s)
		}
	} else {
		fn = func(s string) string {
			return lipgloss.NewStyle().PaddingLeft(4).Render(s)
		}
	}

	fmt.Fprintf(w, "%s\n", fn(i.Title()))
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var keyMsg tea.KeyMsg
	switch msg := msg.(type) {
	case tea.KeyMsg:
		keyMsg = msg
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		}
	}

	switch m.state {
	case stateMenu:
		if keyMsg.String() == "enter" {
			selected := m.list.SelectedItem().(item)
			switch selected.title {
			case "Watermark Single Image":
				m.state = stateSingleInput
				m.status = ""
				m.updateFormItems()
				return m, nil
			case "Watermark Bulk Images":
				m.state = stateBulkInput
				m.status = ""
				m.updateFormItems()
				return m, nil
			case "Exit":
				return m, tea.Quit
			}
		} else {
			var cmd tea.Cmd
			m.list, cmd = m.list.Update(msg)
			return m, cmd
		}
	case stateSingleInput, stateBulkInput:
		var cmd tea.Cmd
		m.formList, cmd = m.formList.Update(msg)
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "enter" {
			selectedItem := m.formList.SelectedItem()
			if selectedItem != nil {
				selected := selectedItem.(item).title
				key := strings.Split(selected, ": ")[0]
				switch key {
				case "Original image file":
					m.currentField = "original"
					m.allowDir = false
					m.loadBrowsingItems()
					m.state = stateFilePicker
					return m, nil
				case "Watermark image file":
					m.currentField = "watermark"
					m.allowDir = false
					m.loadBrowsingItems()
					m.state = stateFilePicker
					return m, nil
				case "Source folder":
					m.currentField = "source"
					m.allowDir = true
					m.loadBrowsingItems()
					m.state = stateFilePicker
					return m, nil
				case "Output file", "Output folder":
					m.currentField = "output"
					m.textInput.Placeholder = "Enter path"
					m.textInput.SetValue(m.values[m.currentField])
					m.textInput.Focus()
					m.state = stateTextInput
					return m, nil
				case "Opacity":
					m.currentField = "opacity"
					m.textInput.Placeholder = "0.0-1.0"
					val := m.values[m.currentField]
					if val == "" {
						val = "0.25"
					}
					m.textInput.SetValue(val)
					m.textInput.Focus()
					m.state = stateTextInput
					return m, nil
				case "Process":
					// Process
					if m.state == stateSingleInput {
						orig := m.values["original"]
						wm := m.values["watermark"]
						out := m.values["output"]
						if orig == "" || wm == "" {
							m.status = "Error: Please set original and watermark images"
							m.updateFormItems()
							return m, nil
						}
						if out == "" {
							out = strings.TrimSuffix(orig, filepath.Ext(orig)) + "_watermarked" + filepath.Ext(orig)
						}
						opacity := parseOpacity(m.values["opacity"])
						if err := WatermarkImage(orig, wm, out, opacity); err != nil {
							m.status = "Error: " + err.Error()
							m.updateFormItems()
							return m, nil
						} else {
							m.status = "Success! Created: " + out
							m.updateFormItems()
							return m, tea.Quit
						}
					} else {
						src := m.values["source"]
						wm := m.values["watermark"]
						out := m.values["output"]
						if src == "" || wm == "" {
							m.status = "Error: Please set source folder and watermark image"
							m.updateFormItems()
							return m, nil
						}
						if out == "" {
							out = src + "_watermarked"
						}
						opacity := parseOpacity(m.values["opacity"])
						if err := BulkWatermark(src, wm, out, opacity); err != nil {
							m.status = "Error: " + err.Error()
							m.updateFormItems()
							return m, nil
						} else {
							m.status = "Success! Processed images to: " + out
							m.updateFormItems()
							return m, tea.Quit
						}
					}
				}
			}
		}
		return m, cmd
	case stateFilePicker:
		var cmd tea.Cmd
		m.browsingList, cmd = m.browsingList.Update(msg)
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "enter" {
			selectedItem := m.browsingList.SelectedItem()
			if selectedItem != nil {
				selected := selectedItem.(item).title
				if selected == ".." {
					m.currentDir = filepath.Dir(m.currentDir)
					m.loadBrowsingItems()
					return m, cmd
				} else if strings.HasSuffix(selected, "/") {
					// directory
					m.currentDir = filepath.Join(m.currentDir, strings.TrimSuffix(selected, "/"))
					m.loadBrowsingItems()
					return m, cmd
				} else {
					// file
					fullPath := filepath.Join(m.currentDir, selected)
					m.values[m.currentField] = fullPath
					m.updateFormItems()
					m.state = m.prevState
					return m, cmd
				}
			}
		}
		return m, cmd
		return m, cmd
	case stateTextInput:
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "enter" {
			m.values[m.currentField] = m.textInput.Value()
			m.updateFormItems()
			m.state = m.prevState
			return m, cmd
		}
		return m, cmd
	}

	return m, nil
}

func (m *model) updateFormItems() {
	title := "Single Image Watermarking"
	if m.state == stateBulkInput {
		title = "Bulk Image Watermarking"
	}
	if m.status != "" {
		title += "\n" + m.status
	}
	m.formList.Title = title

	var items []list.Item
	if m.state == stateSingleInput {
		orig := m.values["original"]
		if orig == "" {
			orig = "Not set"
		}
		wm := m.values["watermark"]
		if wm == "" {
			wm = "Not set"
		}
		out := m.values["output"]
		if out == "" {
			out = "Not set"
		}
		opacity := m.values["opacity"]
		if opacity == "" {
			opacity = "0.25"
		}
		items = []list.Item{
			item{title: "Original image file: " + orig, desc: ""},
			item{title: "Watermark image file: " + wm, desc: ""},
			item{title: "Output file: " + out, desc: ""},
			item{title: "Opacity: " + opacity, desc: ""},
			item{title: "Process", desc: ""},
		}
	} else {
		src := m.values["source"]
		if src == "" {
			src = "Not set"
		}
		wm := m.values["watermark"]
		if wm == "" {
			wm = "Not set"
		}
		out := m.values["output"]
		if out == "" {
			out = "Not set"
		}
		opacity := m.values["opacity"]
		if opacity == "" {
			opacity = "0.25"
		}
		items = []list.Item{
			item{title: "Source folder: " + src, desc: ""},
			item{title: "Watermark image file: " + wm, desc: ""},
			item{title: "Output folder: " + out, desc: ""},
			item{title: "Opacity: " + opacity, desc: ""},
			item{title: "Process", desc: ""},
		}
	}
	m.formList.SetItems(items)
}

func (m model) View() string {
	switch m.state {
	case stateMenu:
		return m.list.View()
	case stateSingleInput, stateBulkInput:
		return m.formList.View()
	case stateFilePicker:
		return m.browsingList.View()
	case stateTextInput:
		return "Enter " + m.currentField + ":\n\n" + m.textInput.View() + "\n\nPress Enter to confirm."
	}
	return ""
}

func (m *model) loadBrowsingItems() {
	files, err := ioutil.ReadDir(m.currentDir)
	if err != nil {
		m.browsingList.SetItems([]list.Item{item{title: "Error reading directory", desc: ""}})
		return
	}

	var items []list.Item
	if m.currentDir != "/" {
		items = append(items, item{title: "..", desc: ""})
	}

	var dirs []list.Item
	var imgs []list.Item

	for _, file := range files {
		name := file.Name()
		if file.IsDir() {
			dirs = append(dirs, item{title: name + "/", desc: ""})
		} else if !m.allowDir && m.isImageFile(name) {
			imgs = append(imgs, item{title: name, desc: ""})
		} else if m.allowDir {
			// for dir selection, don't show files
		}
	}

	// No sort needed since list handles

	items = append(items, dirs...)
	items = append(items, imgs...)

	m.browsingList.SetItems(items)
}

func (m model) isImageFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".gif" || ext == ".bmp" || ext == ".tiff" || ext == ".webp"
}





func newTextInput(placeholder, value string) textinput.Model {
	ti := textinput.New()
	ti.Placeholder = placeholder
	ti.SetValue(value)
	return ti
}

func parseOpacity(s string) float64 {
	var opacity float64
	fmt.Sscanf(s, "%f", &opacity)
	if opacity < 0 || opacity > 1 {
		opacity = 0.25
	}
	return opacity
}