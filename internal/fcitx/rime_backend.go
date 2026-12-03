package fcitx

import "github.com/omarchy/omarchy-rime-go/internal/rime"

// RimeBackend adapts the Rime engine to the controller interface.
type RimeBackend struct {
	Engine *rime.Engine
}

// Schemas returns the installed Rime schemas.
func (b RimeBackend) Schemas() ([]Schema, error) {
	list, err := b.Engine.ListSchemas()
	if err != nil {
		return nil, err
	}

	schemas := make([]Schema, 0, len(list))
	for _, item := range list {
		schemas = append(schemas, Schema{ID: item.SchemaID, Name: item.Name})
	}
	return schemas, nil
}

// CurrentSchema returns the schema of the live session.
func (b RimeBackend) CurrentSchema() (string, string, error) {
	status, err := b.Engine.GetStatus()
	if err != nil {
		return "", "", err
	}
	return status.SchemaID, status.SchemaName, nil
}

// SelectSchema switches the live session to another schema.
func (b RimeBackend) SelectSchema(id string) error {
	return b.Engine.SelectSchema(id)
}
