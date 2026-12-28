package grades

import (
	"context"
	"net/http"
)

// Widget is a saved review widget of a business.
type Widget struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Preset          string            `json:"preset"`
	Settings        map[string]string `json:"settings"`
	CustomCSS       *string           `json:"custom_css"`
	CustomCSSActive bool              `json:"custom_css_active"`
	Paused          bool              `json:"paused"`
	EmbedRef        string            `json:"embed_ref"`
}

// WidgetInput is the body of CreateWidget and UpdateWidget. A nil CustomCSS sends null
// (removes custom CSS on update). Paused is used by UpdateWidget only.
type WidgetInput struct {
	Name      string            `json:"name"`
	Preset    string            `json:"preset"`
	Settings  map[string]string `json:"settings"`
	CustomCSS *string           `json:"custom_css"`
	Paused    *bool             `json:"paused,omitempty"`
}

type widgetEnvelope struct {
	Data Widget `json:"data"`
}

func widgetsPath(business string) (string, error) {
	business, err := pathID(business, "business")
	if err != nil {
		return "", err
	}
	return "/v1/companies/" + business + "/widgets", nil
}

// ListWidgets returns the saved review widgets of a business.
func (c *Client) ListWidgets(ctx context.Context, business string) ([]Widget, error) {
	path, err := widgetsPath(business)
	if err != nil {
		return nil, err
	}
	var out struct {
		Data []Widget `json:"data"`
	}
	if _, err := c.do(ctx, request{method: http.MethodGet, path: path}, &out); err != nil {
		return nil, err
	}
	return out.Data, nil
}

// CreateWidget saves a new review widget.
func (c *Client) CreateWidget(ctx context.Context, business string, in WidgetInput) (*Widget, error) {
	path, err := widgetsPath(business)
	if err != nil {
		return nil, err
	}
	in.Paused = nil
	var out widgetEnvelope
	if _, err := c.do(ctx, request{method: http.MethodPost, path: path, body: in}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

// GetWidget reads one saved widget.
func (c *Client) GetWidget(ctx context.Context, business, id string) (*Widget, error) {
	path, err := widgetsPath(business)
	if err != nil {
		return nil, err
	}
	if id, err = pathID(id, "widget"); err != nil {
		return nil, err
	}
	var out widgetEnvelope
	if _, err := c.do(ctx, request{method: http.MethodGet, path: path + "/" + id}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

// UpdateWidget changes a saved widget.
func (c *Client) UpdateWidget(ctx context.Context, business, id string, in WidgetInput) (*Widget, error) {
	path, err := widgetsPath(business)
	if err != nil {
		return nil, err
	}
	if id, err = pathID(id, "widget"); err != nil {
		return nil, err
	}
	var out widgetEnvelope
	if _, err := c.do(ctx, request{method: http.MethodPut, path: path + "/" + id, body: in}, &out); err != nil {
		return nil, err
	}
	return &out.Data, nil
}

// DeleteWidget deletes a saved widget.
func (c *Client) DeleteWidget(ctx context.Context, business, id string) error {
	path, err := widgetsPath(business)
	if err != nil {
		return err
	}
	if id, err = pathID(id, "widget"); err != nil {
		return err
	}
	_, err = c.do(ctx, request{method: http.MethodDelete, path: path + "/" + id}, nil)
	return err
}
