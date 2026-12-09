package jira

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// MetaField is a field an edit screen or a transition screen shows, with
// its type and the values it allows.
type MetaField struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Required   bool     `json:"required,omitempty"`
	HasDefault bool     `json:"hasDefault,omitempty"`
	Type       string   `json:"type,omitempty"`
	Items      string   `json:"items,omitempty"`
	Custom     string   `json:"custom,omitempty"`
	Allowed    []string `json:"allowed,omitempty"`
	Operations []string `json:"operations,omitempty"`
}

// Transition is a move the workflow allows from an issue's status.
type Transition struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	To         string      `json:"to"`
	ToCategory string      `json:"toCategory,omitempty"`
	Fields     []MetaField `json:"fields,omitempty"`
}

// Edit is a change to an issue's fields: Fields replaces values, Update
// adds to or removes from lists, as PUT /issue takes them.
type Edit struct {
	Fields map[string]any              `json:"fields,omitempty"`
	Update map[string][]map[string]any `json:"update,omitempty"`
}

type rawMeta struct {
	Required        bool   `json:"required"`
	HasDefaultValue bool   `json:"hasDefaultValue"`
	Name            string `json:"name"`
	Schema          struct {
		Type   string `json:"type"`
		Items  string `json:"items"`
		System string `json:"system"`
		Custom string `json:"custom"`
	} `json:"schema"`
	AllowedValues []struct {
		ID    flexString `json:"id"`
		Name  string     `json:"name"`
		Value string     `json:"value"`
	} `json:"allowedValues"`
	Operations []string `json:"operations"`
}

func (r rawMeta) field(id string) MetaField {
	f := MetaField{ID: id, Name: r.Name, Required: r.Required, HasDefault: r.HasDefaultValue,
		Type: r.Schema.Type, Items: r.Schema.Items, Custom: r.Schema.Custom, Operations: r.Operations}
	for _, v := range r.AllowedValues {
		switch {
		case v.Name != "":
			f.Allowed = append(f.Allowed, v.Name)
		case v.Value != "":
			f.Allowed = append(f.Allowed, v.Value)
		}
	}
	return f
}

func issuePath(key string) (string, error) {
	if key == "" || key == "." || key == ".." || strings.ContainsAny(key, "/\\?#") {
		return "", ErrNotFound
	}
	return apiRoot + "/issue/" + url.PathEscape(key), nil
}

// Transitions lists the moves the workflow allows from the issue's status,
// with the fields each one's screen shows.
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
			Fields map[string]rawMeta `json:"fields"`
		} `json:"transitions"`
	}
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return nil, err
	}
	out := make([]Transition, 0, len(raw.Transitions))
	for _, t := range raw.Transitions {
		tr := Transition{ID: string(t.ID), Name: t.Name, To: t.To.Name, ToCategory: t.To.StatusCategory.Key}
		for id, f := range t.Fields {
			tr.Fields = append(tr.Fields, f.field(id))
		}
		slices.SortFunc(tr.Fields, func(a, b MetaField) int { return strings.Compare(a.ID, b.ID) })
		out = append(out, tr)
	}
	return out, nil
}

// EditMeta lists the fields this user may change on the issue, keyed by id.
func (c *Client) EditMeta(ctx context.Context, key string) (map[string]MetaField, error) {
	path, err := issuePath(key)
	if err != nil {
		return nil, err
	}
	res, err := c.get(ctx, path+"/editmeta", nil, "")
	if err != nil {
		return nil, err
	}
	var raw struct {
		Fields map[string]rawMeta `json:"fields"`
	}
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return nil, err
	}
	out := make(map[string]MetaField, len(raw.Fields))
	for id, f := range raw.Fields {
		out[id] = f.field(id)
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
	if json.Unmarshal(res.body, &raw) != nil {
		return Comment{}, nil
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

// AssignableUsers finds the users who may be given this issue, matching
// q against their login, name and email. It needs only project
// permissions, unlike a site-wide user search.
func (c *Client) AssignableUsers(ctx context.Context, key, q string) ([]User, error) {
	v := url.Values{}
	v.Set("issueKey", key)
	v.Set("username", q)
	v.Set("maxResults", "50")
	return c.users(ctx, apiRoot+"/user/assignable/search", v)
}

// FindUsers searches every user of the site, active or not.
func (c *Client) FindUsers(ctx context.Context, q string) ([]User, error) {
	v := url.Values{}
	v.Set("username", q)
	v.Set("includeInactive", "true")
	v.Set("maxResults", "50")
	return c.users(ctx, apiRoot+"/user/search", v)
}

func (c *Client) users(ctx context.Context, path string, q url.Values) ([]User, error) {
	res, err := c.get(ctx, path, q, "")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		rawUser
		Active *bool `json:"active"`
	}
	if err := json.Unmarshal(res.body, &raw); err != nil {
		return nil, err
	}
	out := make([]User, 0, len(raw))
	for _, u := range raw {
		out = append(out, User{Name: u.login(), Display: u.DisplayName, Email: u.Email, Inactive: u.Active != nil && !*u.Active})
	}
	return out, nil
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
