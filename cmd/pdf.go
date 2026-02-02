package cmd

import (
	"fmt"
	"log"

	"github.com/spf13/cobra"
)

var opacityPDF float64
var outFileNamePDF string
var defaultOpacityPDF = 0.25

// pdfCmd represents the pdf command
var pdfCmd = &cobra.Command{
	Use:   "pdf",
	Short: "pdf is used to watermark a single PDF",
	Long: `The "pdf" command is used to watermark a single PDF. It takes
	a PDF file and an image file as its arguments, and will overlay the image over
	the PDF with the default opacity. The level of opacity can be specified with the
	"--opacity" or "-o" flag. By default, the first PDF file will be overwritten with
	the new "watermarked" PDF, to output to a new file use the "--name" or "-n" flag and
	provide a name for the new file.`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if outFileNamePDF == "" {
			outFileNamePDF = args[0]
		}
		if opacityPDF > 1.0 || opacityPDF < 0.0 {
			fmt.Printf("Invalid opacity entered (opacity must be between 0.0 and 1.0), defaulting to %v ...\n", defaultOpacityPDF)
			opacityPDF = defaultOpacityPDF
		}
		if err := WatermarkPDF(args[0], args[1], outFileNamePDF, opacityPDF); err != nil {
			log.Fatalf("Unable to watermark PDF, received the following error: %s", err.Error())
		}
	},
}

func init() {
	rootCmd.AddCommand(pdfCmd)
	pdfCmd.Flags().Float64VarP(&opacityPDF, "opacity", "o", defaultOpacityPDF, fmt.Sprintf("Opacity can be used to overwrite the default opacity (%v) of the image being used as the watermark. It expects a float between 0.0 and 1.0.", defaultOpacityPDF))
	pdfCmd.Flags().StringVarP(&outFileNamePDF, "name", "n", "", "Name can be used to output the watermarked PDF to a new file with the provided name.")
}