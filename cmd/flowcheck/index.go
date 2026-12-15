package main

// Index is docs/flows/index.json, which the viewer's home page lists. It
// is generated from the flows; flows-check fails when it is stale.
type Index struct {
	Flows []IndexEntry `json:"flows"`
}

// IndexEntry summarises one flow.
type IndexEntry struct {
	Slug        string     `json:"slug"`
	Name        string     `json:"name"`
	Summary     string     `json:"summary"`
	Entrypoint  Entrypoint `json:"entrypoint"`
	UseCases    []string   `json:"useCases"`
	Status      string     `json:"status"`
	Planned     int        `json:"planned"`
	Implemented int        `json:"implemented"`
	UpdatedAt   string     `json:"updatedAt"`
	Commit      string     `json:"commit,omitempty"`
}

func indexEntry(f Flow) IndexEntry {
	e := IndexEntry{Slug: f.Meta.Slug, Name: f.Meta.Name, Summary: f.Meta.Summary, Entrypoint: f.Meta.Entrypoint,
		UseCases: f.Meta.UseCases, Status: f.Meta.Status, UpdatedAt: f.Meta.UpdatedAt, Commit: f.Meta.Commit}
	for _, n := range f.Nodes {
		if n.Status == statusPlanned {
			e.Planned++
		} else {
			e.Implemented++
		}
	}
	return e
}
