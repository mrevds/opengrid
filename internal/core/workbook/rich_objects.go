package workbook

import "opengrid/internal/core/coord"

// EquationSpec represents an office equation floating over a worksheet (m:oMath).
type EquationSpec struct {
	ID       string         `json:"id"`
	Latex    string         `json:"latex"`
	OMML     string         `json:"omml,omitempty"`
	Anchor   *coord.CellRef `json:"anchor,omitempty"`
	OffX     float64        `json:"offX,omitempty"`
	OffY     float64        `json:"offY,omitempty"`
	X        float64        `json:"x"`
	Y        float64        `json:"y"`
	Width    float64        `json:"width"`
	Height   float64        `json:"height"`
	FontSize float64        `json:"fontSize,omitempty"`
	Color    string         `json:"color,omitempty"`
}

// SmartArtNode is a hierarchical text item inside a SmartArt diagram.
type SmartArtNode struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Level int    `json:"level"`
}

// SmartArtSpec represents an editable SmartArt diagram (or read-only imported diagram cache).
type SmartArtSpec struct {
	ID           string         `json:"id"`
	Layout       string         `json:"layout"`
	Category     string         `json:"category"`
	Palette      string         `json:"palette,omitempty"`
	Nodes        []SmartArtNode `json:"nodes"`
	Anchor       *coord.CellRef `json:"anchor,omitempty"`
	OffX         float64        `json:"offX,omitempty"`
	OffY         float64        `json:"offY,omitempty"`
	X            float64        `json:"x"`
	Y            float64        `json:"y"`
	Width        float64        `json:"width"`
	Height       float64        `json:"height"`
	CachedShapes []ShapeSpec    `json:"cachedShapes,omitempty"`
	ReadOnly     bool           `json:"readOnly,omitempty"`
}

// EmbeddedObjectSpec represents a file embedded inside the worksheet (xl/embeddings/*).
type EmbeddedObjectSpec struct {
	ID       string         `json:"id"`
	FileName string         `json:"fileName"`
	MimeType string         `json:"mimeType"`
	Label    string         `json:"label"`
	PartPath string         `json:"partPath,omitempty"`
	Data     []byte         `json:"-"`
	Anchor   *coord.CellRef `json:"anchor,omitempty"`
	OffX     float64        `json:"offX,omitempty"`
	OffY     float64        `json:"offY,omitempty"`
	X        float64        `json:"x"`
	Y        float64        `json:"y"`
	Width    float64        `json:"width"`
	Height   float64        `json:"height"`
}

func cloneCellRefPtr(ref *coord.CellRef) *coord.CellRef {
	if ref == nil {
		return nil
	}
	cp := *ref
	return &cp
}

// CloneEquations deep-copies a slice of EquationSpec.
func CloneEquations(in []EquationSpec) []EquationSpec {
	if len(in) == 0 {
		return nil
	}
	out := make([]EquationSpec, len(in))
	for i, eq := range in {
		eq.Anchor = cloneCellRefPtr(eq.Anchor)
		out[i] = eq
	}
	return out
}

// CloneSmartArts deep-copies a slice of SmartArtSpec.
func CloneSmartArts(in []SmartArtSpec) []SmartArtSpec {
	if len(in) == 0 {
		return nil
	}
	out := make([]SmartArtSpec, len(in))
	for i, sa := range in {
		sa.Anchor = cloneCellRefPtr(sa.Anchor)
		if len(sa.Nodes) > 0 {
			sa.Nodes = append([]SmartArtNode(nil), sa.Nodes...)
		}
		if len(sa.CachedShapes) > 0 {
			shapes := make([]ShapeSpec, len(sa.CachedShapes))
			for j, sp := range sa.CachedShapes {
				sp.Anchor = cloneCellRefPtr(sp.Anchor)
				shapes[j] = sp
			}
			sa.CachedShapes = shapes
		}
		out[i] = sa
	}
	return out
}

// CloneEmbeddedObjects deep-copies a slice of EmbeddedObjectSpec including binary payloads.
func CloneEmbeddedObjects(in []EmbeddedObjectSpec) []EmbeddedObjectSpec {
	if len(in) == 0 {
		return nil
	}
	out := make([]EmbeddedObjectSpec, len(in))
	for i, obj := range in {
		obj.Anchor = cloneCellRefPtr(obj.Anchor)
		if len(obj.Data) > 0 {
			obj.Data = append([]byte(nil), obj.Data...)
		}
		out[i] = obj
	}
	return out
}
