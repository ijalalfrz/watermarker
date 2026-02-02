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
	stateSinglePDFInput
	stateBulkPDFInput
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
		item{title: "Watermark Single PDF", desc: ""},
		item{title: "Watermark Bulk PDFs", desc: ""},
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
			return lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true).Render("➤ " + s)
		}
	} else {
		fn = func(s string) string {
			return lipgloss.NewStyle().PaddingLeft(2).Render(s)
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
			case "Watermark Single PDF":
				m.state = stateSinglePDFInput
				m.status = ""
				m.updateFormItems()
				return m, nil
			case "Watermark Bulk PDFs":
				m.state = stateBulkPDFInput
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
	case stateSingleInput, stateBulkInput, stateSinglePDFInput, stateBulkPDFInput:
		var cmd tea.Cmd
		m.formList, cmd = m.formList.Update(msg)
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "enter" {
			selectedItem := m.formList.SelectedItem()
			if selectedItem != nil {
				selected := selectedItem.(item).title
				key := strings.Split(selected, ": ")[0]
				switch key {
				case "Original image file", "Original PDF file":
					if key == "Original image file" {
						m.currentField = "original"
					} else {
						m.currentField = "originalpdf"
					}
					m.prevState = m.state
					m.allowDir = false
					m.loadBrowsingItems()
					m.state = stateFilePicker
					return m, nil
				case "Watermark image file":
					m.prevState = m.state
					m.currentField = "watermark"
					m.allowDir = false
					m.loadBrowsingItems()
					m.state = stateFilePicker
					return m, nil
				case "Source folder":
					m.prevState = m.state
					m.currentField = "source"
					m.allowDir = true
					m.loadBrowsingItems()
					m.state = stateFilePicker
					return m, nil
				case "Output file", "Output folder":
					m.prevState = m.state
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
					} else if m.state == stateSinglePDFInput {
						orig := m.values["originalpdf"]
						wm := m.values["watermark"]
						out := m.values["output"]
						if orig == "" || wm == "" {
							m.status = "Error: Please set original PDF and watermark image"
							m.updateFormItems()
							return m, nil
						}
						if out == "" {
							out = strings.TrimSuffix(orig, filepath.Ext(orig)) + "_watermarked" + filepath.Ext(orig)
						}
						opacity := parseOpacity(m.values["opacity"])
						m.status = fmt.Sprintf("Processing: PDF='%s', WM='%s', OUT='%s', OPACITY=%.2f", orig, wm, out, opacity)
						m.updateFormItems()
						if err := WatermarkPDF(orig, wm, out, opacity); err != nil {
							m.status = "Error: " + err.Error()
							m.updateFormItems()
							return m, nil
						} else {
							m.status = "Success! Created: " + out
							m.updateFormItems()
							return m, tea.Quit
						}
					} else if m.state == stateBulkInput {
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
					} else if m.state == stateBulkPDFInput {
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
						if err := BulkWatermarkPDF(src, wm, out, opacity); err != nil {
							m.status = "Error: " + err.Error()
							m.updateFormItems()
							return m, nil
						} else {
							m.status = "Success! Processed PDFs to: " + out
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
		if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "tab" && m.allowDir {
			// select the current directory
			m.values[m.currentField] = m.currentDir
			m.state = m.prevState
			m.updateFormItems()
			return m, nil
		} else if keyMsg, ok := msg.(tea.KeyMsg); ok && keyMsg.String() == "enter" {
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
					m.state = m.prevState
					m.updateFormItems()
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
			m.state = m.prevState
			m.updateFormItems()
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
	} else if m.state == stateSinglePDFInput {
		title = "Single PDF Watermarking"
	} else if m.state == stateBulkPDFInput {
		title = "Bulk PDF Watermarking"
	}
	if m.status != "" {
		status := m.status
		if strings.HasPrefix(status, "Error") {
			status = "\x1b[31m" + status + "\x1b[0m"
		}
		title += "\n" + status
	}
	m.formList.Title = title

	var items []list.Item
	if m.state == stateSingleInput || m.state == stateSinglePDFInput {
		fieldName := "Original image file"
		valueKey := "original"
		if m.state == stateSinglePDFInput {
			fieldName = "Original PDF file"
			valueKey = "originalpdf"
		}
		orig := m.values[valueKey]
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
			item{title: fieldName + ": " + orig, desc: ""},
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
	m.formList.Select(0) // Reset selection to first item
}

func (m model) View() string {
	switch m.state {
	case stateMenu:
		return m.list.View()
	case stateSingleInput, stateBulkInput, stateSinglePDFInput, stateBulkPDFInput:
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
		} else if !m.allowDir && m.isFileAllowed(name) {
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

func (m model) isPDFFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".pdf"
}

func (m model) isFileAllowed(name string) bool {
	if m.currentField == "watermark" || m.currentField == "original" {
		return m.isImageFile(name)
	} else if m.currentField == "originalpdf" {
		return m.isPDFFile(name)
	}
	return false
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