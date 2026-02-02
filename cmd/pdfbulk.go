package cmd

import (
	"fmt"
	"log"

	"github.com/spf13/cobra"
)

var opacityBulkPDF float64
var outputFolderPDF string
var defaultOpacityBulkPDF = 0.25

// pdfbulkCmd represents the pdfbulk command
var pdfbulkCmd = &cobra.Command{
	Use:   "pdfbulk",
	Short: "pdfbulk is used to watermark all PDFs in a folder",
	Long: `The "pdfbulk" command is used to watermark multiple PDFs at once. It takes
	two arguments, first a folder containing PDFs to be watermarked, and second
	an image to apply as the watermark. The level of opacity for the watermark image
	can be overwritten with the "--opacity" or "-o" flag. By default, the watermarked
	PDFs will be saved in a new folder named "watermarked" within the current directory,
	to override the "watermarked" folder name use the "--name" or "-n" flag and
	provide a name for the new folder.`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if opacityBulkPDF > 1.0 || opacityBulkPDF < 0.0 {
			fmt.Printf("Invalid opacity entered (opacity must be between 0.0 and 1.0), defaulting to %v ...\n", defaultOpacityBulkPDF)
			opacityBulkPDF = defaultOpacityBulkPDF
		}
		if err := BulkWatermarkPDF(args[0], args[1], outputFolderPDF, opacityBulkPDF); err != nil {
			log.Fatalf("Unable to bulk watermark PDFs in folder, received the following error: %s", err.Error())
		}
	},
}

func init() {
	rootCmd.AddCommand(pdfbulkCmd)
	pdfbulkCmd.Flags().Float64VarP(&opacityBulkPDF, "opacity", "o", defaultOpacityBulkPDF, fmt.Sprintf("Opacity can be used to overwrite the default opacity (%v) of the image being used as the watermark. It expects a float between 0.0 and 1.0.", defaultOpacityBulkPDF))
	pdfbulkCmd.Flags().StringVarP(&outputFolderPDF, "name", "n", "watermarked/", "Name can be used to customize the name of the generated folder containing the new watermarked PDFs.")
}