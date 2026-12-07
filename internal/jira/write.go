package jira

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

// Transition is a move the workflow allows from an issue's status.
type Transition struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	To         string   `json:"to"`
	ToCategory string   `json:"toCategory,omitempty"`
	Required   []string `json:"required,omitempty"`
}

// Edit is a change to an issue's fields: Fields replaces values, Update
// adds to or removes from lists, as PUT /issue takes them.
type Edit struct {
	Fields map[string]any              `json:"fields,omitempty"`
	Update map[string][]map[string]any `json:"update,omitempty"`
}

func issuePath(key string) (string, error) {
	if key == "" || key == "." || key == ".." || strings.ContainsAny(key, "/\\?#") {
		return "", ErrNotFound
	}
	return apiRoot + "/issue/" + url.PathEscape(key), nil
}

// Transitions lists the moves the workflow allows from the issue's status,
// with the fields each one requires.
func (c *Client) Transitions(ctx context.Context, key string) ([]Transition, error) {
	path, err := issuePath(key)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("expand", "transitions.fields")
	res, err := c.get(ctx, path+"/transitions", q, "")
	if err != nil {
		return nil, err
	}
	var raw struct {
		Transitions []struct {
			ID   flexString `json:"id"`
			Name string     `json:"name"`
			To   struct {
				Name           string `json:"name"`
				StatusCategory struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"to"`
			Fields map[string]struct {
				Required bool   `json:"required"`
				Name     string `json:"name"`
			} `json:"fields"`
		} `json:"transitions"`
	}
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return nil, err
	}
	out := make([]Transition, 0, len(raw.Transitions))
	for _, t := range raw.Transitions {
		tr := Transition{ID: string(t.ID), Name: t.Name, To: t.To.Name, ToCategory: t.To.StatusCategory.Key}
		for id, f := range t.Fields {
			if f.Required {
				tr.Required = append(tr.Required, id)
			}
		}
		out = append(out, tr)
	}
	return out, nil
}

// Transition moves the issue. fields fills the transition's screen, such
// as {"resolution": {"name": "Done"}}.
func (c *Client) Transition(ctx context.Context, key, id string, fields map[string]any) error {
	path, err := issuePath(key)
	if err != nil {
		return err
	}
	body := map[string]any{"transition": map[string]string{"id": id}}
	if len(fields) > 0 {
		body["fields"] = fields
	}
	_, err = c.send(ctx, http.MethodPost, path+"/transitions", body)
	return err
}

// AddComment adds a comment in Jira wiki markup.
func (c *Client) AddComment(ctx context.Context, key, body string) (Comment, error) {
	path, err := issuePath(key)
	if err != nil {
		return Comment{}, err
	}
	res, err := c.send(ctx, http.MethodPost, path+"/comment", map[string]string{"body": body})
	if err != nil || len(res.body) == 0 {
		return Comment{}, err
	}
	var raw rawComment
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return Comment{}, err
	}
	com := Comment{ID: string(raw.ID), Body: string(raw.Body), Created: parseTime(raw.Created)}
	if raw.Author != nil {
		com.Author = raw.Author.DisplayName
	}
	return com, nil
}

// Assign gives the issue to the user with this login; nil leaves it
// unassigned.
func (c *Client) Assign(ctx context.Context, key string, login *string) error {
	path, err := issuePath(key)
	if err != nil {
		return err
	}
	_, err = c.send(ctx, http.MethodPut, path+"/assignee", map[string]*string{"name": login})
	return err
}

// EditIssue changes the issue's fields.
func (c *Client) EditIssue(ctx context.Context, key string, e Edit) error {
	path, err := issuePath(key)
	if err != nil {
		return err
	}
	_, err = c.send(ctx, http.MethodPut, path, e)
	return err
}

// FieldIDs maps each field's name, in lower case, to its id, such as
// "story points" to customfield_10002.
func (c *Client) FieldIDs(ctx context.Context) (map[string]string, error) {
	res, err := c.get(ctx, apiRoot+"/field", nil, "")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(raw))
	for _, f := range raw {
		if f.Name != "" {
			out[strings.ToLower(f.Name)] = f.ID
		}
	}
	return out, nil
}
