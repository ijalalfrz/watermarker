package cmd

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"

	"github.com/pkg/errors"

	"os/exec"
	"sort"
	"strings"

	"github.com/disintegration/imaging"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// FileImage represents an image file
type FileImage struct {
	Name  string
	Image image.Image
}

// WatermarkImage overlays `watermarkFile` on top of `originalFile` with the specified `opacity` and saves
// the resulting image to `outputFile`. The watermark is resized to 1/15 of the original size and tiled diagonally.
func WatermarkImage(originalFile, watermarkFile, outputFile string, opacity float64) error {
	// Open original image.
	src, err := imaging.Open(originalFile)
	if err != nil {
		return errors.Wrap(err, "failed to open original image")
	}
	src = imaging.Clone(src) // Ensure consistent image format

	// Open the image to use as the watermark
	watermark, err := imaging.Open(watermarkFile)
	if err != nil {
		return errors.Wrap(err, "failed to open watermark image")
	}
	watermark = imaging.Clone(watermark) // Ensure consistent image format

	// Get original dimensions
	srcBounds := src.Bounds()
	srcWidth := srcBounds.Dx()
	srcHeight := srcBounds.Dy()

	// Resize watermark to 1/15 of the original size
	wmWidth := srcWidth / 15
	wmHeight := srcHeight / 15
	if wmWidth < 1 {
		wmWidth = 1
	}
	if wmHeight < 1 {
		wmHeight = 1
	}
	resizedWM := imaging.Resize(watermark, wmWidth, wmHeight, imaging.Lanczos)

	// Create a new image for the tiled watermark
	tiledWM := imaging.New(srcWidth, srcHeight, color.RGBA{0, 0, 0, 0}) // transparent

	// Tile the resized watermark diagonally
	for y := 0; y < srcHeight; y += wmHeight {
		for x := 0; x < srcWidth; x += wmWidth {
			// Offset for diagonal effect
			offsetX := x + (y / wmHeight) * (wmWidth / 2) % wmWidth
			offsetY := y
			tiledWM = imaging.Paste(tiledWM, resizedWM, image.Pt(offsetX, offsetY))
		}
	}

	// Debug: save the tiled watermark
	debugTiled := outputFile + "_tiled.png"
	imaging.Save(tiledWM, debugTiled)

	// Overlay the tiled watermark on the original image with the specified opacity
	marked := imaging.Overlay(src, tiledWM, image.Pt(0, 0), opacity)

	// Save the watermarked image
	err = imaging.Save(marked, outputFile)
	if err != nil {
		return errors.Wrap(err, "failed to save new watermarked image")
	}
	return nil
}

// BulkWatermark searches for image files in `srcFolder` and watermarks them all by overlaying each one with the image
// in `watermarkFile`, using the specified opacity. Watermarked images are then saved to `outputFolder`.
func BulkWatermark(srcFolder, watermarkFile, outputFolder string, opacity float64) error {
	// Open the image to use as the watermark
	watermark, err := imaging.Open(watermarkFile)
	if err != nil {
		return errors.Wrap(err, "failed to open watermark image")
	}

	// Get the image files from the srcFolder
	files, err := ioutil.ReadDir(srcFolder)
	if err != nil {
		return errors.Wrap(err, "failed to get files from source folder")
	}

	var images []FileImage
	for _, file := range files {
		image, err := imaging.Open(srcFolder + file.Name())
		if err != nil {
			fmt.Printf("Skipping file %s ...\n", file.Name())
			continue
		} else {
			fmt.Printf("Found image file %s\n", file.Name())
			images = append(images, FileImage{Name: file.Name(), Image: image})
		}
	}

	if len(images) == 0 {
		fmt.Println("No images found in source folder. Did you forget to add a trailing '/' to the directory name?")
		return nil
	}

	// Convert the images
	fmt.Println("Watermarking images...")
	var watermarked []FileImage
	for _, img := range images {
		watermarked = append(watermarked, FileImage{Name: img.Name, Image: imaging.OverlayCenter(img.Image, watermark, opacity)})
	}

	// Save the images
	fmt.Println("Saving images...")
	os.Mkdir(outputFolder, 0700)
	for _, marked := range watermarked {
		err = imaging.Save(marked.Image, outputFolder+marked.Name)
		if err != nil {
			fmt.Printf("Failed to save watermarked image %s, received error %s\n", marked.Name, err.Error())
			continue
		}
	}

	return nil
}

// WatermarkPDF overlays `watermarkImg` on top of `originalPDF` with the specified `opacity` and saves
// the resulting PDF to `outputPDF`. The watermark is resized to 1/15 of the page size and tiled diagonally.
// Uses fallback method: convert PDF to images, watermark each, recreate PDF.
func WatermarkPDF(originalPDF, watermarkImg, outputPDF string, opacity float64) error {
	// Check if files exist
	if _, err := os.Stat(originalPDF); err != nil {
		return errors.Wrap(err, "original PDF not found")
	}
	if _, err := os.Stat(watermarkImg); err != nil {
		return errors.Wrap(err, "watermark image not found")
	}

	// Check if pdftoppm is available
	if err := exec.Command("pdftoppm", "--help").Run(); err != nil {
		return errors.New("pdftoppm not available, install poppler-utils")
	}

	// Create temp dir
	tempDir, err := ioutil.TempDir("", "pdfwatermark")
	if err != nil {
		return errors.Wrap(err, "failed to create temp dir")
	}
	// defer os.RemoveAll(tempDir) // Uncomment to keep temp files for debugging

	// Convert PDF to images
	outputPrefix := filepath.Join(tempDir, "page")
	cmd := exec.Command("pdftoppm", "-png", originalPDF, outputPrefix)
	if err := cmd.Run(); err != nil {
		return errors.Wrap(err, "failed to convert PDF to images")
	}

	// Find the image files
	files, err := ioutil.ReadDir(tempDir)
	if err != nil {
		return errors.Wrap(err, "failed to read temp dir")
	}

	var pageImages []string
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".png") {
			pageImages = append(pageImages, filepath.Join(tempDir, f.Name()))
		}
	}

	// Sort to ensure order
	sort.Strings(pageImages)

	// Watermark each image
	var watermarkedImages []string
	for i, img := range pageImages {
		outImg := filepath.Join(tempDir, fmt.Sprintf("wm_%d.png", i))
		if err := WatermarkImage(img, watermarkImg, outImg, opacity); err != nil {
			return errors.Wrapf(err, "failed to watermark page %d", i+1)
		}
		watermarkedImages = append(watermarkedImages, outImg)
	}

	// Open the watermarked images as readers
	var readers []io.Reader
	var openedFiles []*os.File
	for _, img := range watermarkedImages {
		f, err := os.Open(img)
		if err != nil {
			return errors.Wrapf(err, "failed to open watermarked image %s", img)
		}
		openedFiles = append(openedFiles, f)
		readers = append(readers, f)
	}
	defer func() {
		for _, f := range openedFiles {
			f.Close()
		}
	}()

	// Create output file
	outFile, err := os.Create(outputPDF)
	if err != nil {
		return errors.Wrap(err, "failed to create output PDF")
	}
	defer outFile.Close()

	// Create PDF from watermarked images
	err = api.ImportImages(nil, outFile, readers, nil, nil)
	if err != nil {
		return errors.Wrap(err, "failed to create PDF from images")
	}

	return nil
}

// BulkWatermarkPDF searches for PDF files in `srcFolder` and watermarks them all by overlaying each one with the image
// in `watermarkImg`, using the specified opacity. Watermarked PDFs are then saved to `outputFolder`.
func BulkWatermarkPDF(srcFolder, watermarkImg, outputFolder string, opacity float64) error {
	// Get the PDF files from the srcFolder
	files, err := ioutil.ReadDir(srcFolder)
	if err != nil {
		return errors.Wrap(err, "failed to get files from source folder")
	}

	var pdfs []string
	for _, file := range files {
		if filepath.Ext(file.Name()) == ".pdf" {
			pdfs = append(pdfs, file.Name())
		}
	}

	if len(pdfs) == 0 {
		fmt.Println("No PDFs found in source folder.")
		return nil
	}

	// Create output folder
	os.Mkdir(outputFolder, 0700)

	// Process each PDF
	for _, pdf := range pdfs {
		inputPath := filepath.Join(srcFolder, pdf)
		outputPath := filepath.Join(outputFolder, pdf)
		fmt.Printf("Watermarking PDF %s\n", pdf)
		if err := WatermarkPDF(inputPath, watermarkImg, outputPath, opacity); err != nil {
			fmt.Printf("Failed to watermark PDF %s: %s\n", pdf, err.Error())
			continue
		}
	}

	return nil
}
