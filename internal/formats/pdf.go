package formats

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/eemirhanzeyrek/untag/internal/metadata"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func init() {
	// Prevent pdfcpu from creating a config directory in the user's home/Library folder.
	model.ConfigPath = "disable"
}

// PDFHandler inspects and strips Info Dictionary, custom properties, and XMP metadata from PDF files.
type PDFHandler struct{}

func NewPDFHandler() *PDFHandler {
	return &PDFHandler{}
}

func (h *PDFHandler) Name() string {
	return "PDF"
}

func (h *PDFHandler) Supports(ext string, header []byte) bool {
	if len(header) >= 5 && bytes.Equal(header[:5], []byte("%PDF-")) {
		return true
	}
	return ext == ".pdf"
}

func (h *PDFHandler) Inspect(path string, _ metadata.Profile) ([]metadata.Tag, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed

	ctx, err := api.ReadContext(context.Background(), f, conf)
	if err != nil {
		return nil, fmt.Errorf("read pdf: %w", err)
	}
	if err := api.ValidateContext(context.Background(), ctx); err != nil {
		return nil, fmt.Errorf("validate pdf: %w", err)
	}

	xrt := ctx.XRefTable
	var tags []metadata.Tag

	addTag := func(key, val, src string, risk metadata.RiskLevel) {
		val = strings.TrimSpace(val)
		if val == "" {
			return
		}
		// Ignore pdfcpu's own default placeholder if present without real data.
		tags = append(tags, metadata.Tag{
			Key:    key,
			Value:  truncate(val, 80),
			Source: src,
			Risk:   risk,
		})
	}

	addTag("Author", xrt.Author, "PDF", metadata.RiskHigh)
	addTag("Creator", xrt.Creator, "PDF", metadata.RiskMedium)
	addTag("Producer", xrt.Producer, "PDF", metadata.RiskMedium)
	addTag("Creation Date", xrt.CreationDate, "PDF", metadata.RiskMedium)
	addTag("Modify Date", xrt.ModDate, "PDF", metadata.RiskMedium)
	addTag("Title", xrt.Title, "PDF", metadata.RiskLow)
	addTag("Subject", xrt.Subject, "PDF", metadata.RiskLow)
	addTag("Keywords", xrt.Keywords, "PDF", metadata.RiskLow)

	if len(xrt.Properties) > 0 {
		keys := make([]string, 0, len(xrt.Properties))
		for k := range xrt.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			addTag("Property: "+k, xrt.Properties[k], "PDF", metadata.RiskMedium)
		}
	}

	if xrt.CatalogXMPMeta != nil {
		tags = append(tags, metadata.Tag{
			Key:    "XMP Metadata Stream",
			Value:  "present",
			Source: "XMP",
			Risk:   metadata.RiskMedium,
		})
	} else if xrt.RootDict != nil {
		if _, hasMeta := xrt.RootDict["Metadata"]; hasMeta {
			tags = append(tags, metadata.Tag{
				Key:    "XMP Metadata Stream",
				Value:  "present",
				Source: "XMP",
				Risk:   metadata.RiskMedium,
			})
		}
	}

	return tags, nil
}

func (h *PDFHandler) Clean(srcPath, dstPath string, _ metadata.CleanOptions) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	conf.WriteObjectStream = true
	conf.WriteXRefStream = true
	conf.PreserveInfoDict = true

	ctx, err := api.ReadContext(context.Background(), f, conf)
	if err != nil {
		return fmt.Errorf("read pdf: %w", err)
	}
	if err := api.ValidateContext(context.Background(), ctx); err != nil {
		return fmt.Errorf("validate pdf: %w", err)
	}

	xrt := ctx.XRefTable

	// Strip all Info Dictionary fields.
	xrt.Title = ""
	xrt.Subject = ""
	xrt.Author = ""
	xrt.Creator = ""
	xrt.Producer = ""
	xrt.CreationDate = ""
	xrt.ModDate = ""
	xrt.Keywords = ""
	xrt.KeywordList = nil
	xrt.Properties = nil
	xrt.CatalogXMPMeta = nil

	// Replace Info dictionary with an empty dictionary so PreserveInfoDict prevents
	// pdfcpu from injecting its own Producer/CreationDate/ModDate on write.
	if xrt.Info != nil {
		if entry, ok := xrt.Table[xrt.Info.ObjectNumber.Value()]; ok {
			entry.Object = types.Dict{}
		}
	} else {
		ir, err := xrt.IndRefForNewObject(types.Dict{})
		if err == nil {
			xrt.Info = ir
		}
	}
	xrt.DirectInfoDict = nil

	// Remove XMP Metadata stream from Catalog (RootDict).
	if xrt.RootDict != nil {
		delete(xrt.RootDict, "Metadata")
	}

	if err := api.WriteContextFile(context.Background(), ctx, dstPath); err != nil {
		return fmt.Errorf("write cleaned pdf: %w", err)
	}
	return nil
}
