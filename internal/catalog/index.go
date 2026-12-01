package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
)

// IndexFormat is the version of the format of index.json. New fields are added without
// changing it; it changes only if a reader of the old format would misread the file.
const IndexFormat = 1

// Index is the content of index.json.
type Index struct {
	Format    int             `json:"format"`
	Templates []IndexTemplate `json:"templates"`
}

// IndexTemplate describes one template in index.json.
type IndexTemplate struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Kind        string      `json:"kind"`
	MinVersion  string      `json:"minVersion"`
	Files       []IndexFile `json:"files"`
}

// IndexFile is a file of a template folder: its path relative to the folder (e.g.
// "files/workflows/{name}.workflow.yaml"), size in bytes and SHA-256 in hex.
type IndexFile struct {
	Path   string `json:"path"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

// BuildIndex returns the index of all templates, sorted by id.
func (r *Repo) BuildIndex() Index {
	idx := Index{Format: IndexFormat, Templates: []IndexTemplate{}}
	for _, t := range r.Templates {
		it := IndexTemplate{
			ID:          t.ID,
			Name:        t.Name,
			Description: t.Description,
			Kind:        t.Kind,
			MinVersion:  t.MinVersion,
		}
		for _, p := range t.Paths() {
			sum := sha256.Sum256(t.Content[p])
			it.Files = append(it.Files, IndexFile{Path: p, Size: len(t.Content[p]), SHA256: hex.EncodeToString(sum[:])})
		}
		idx.Templates = append(idx.Templates, it)
	}
	slices.SortFunc(idx.Templates, func(a, b IndexTemplate) int { return strings.Compare(a.ID, b.ID) })
	return idx
}

// Encode returns index.json: indented by two spaces, without HTML escaping, with a
// final newline. The same templates always give the same bytes.
func (idx Index) Encode() ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(idx); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
