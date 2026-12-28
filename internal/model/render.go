package model

import (
	"bytes"
	"fmt"
	"text/template"
)

// RenderContext is the data root for template execution.
type RenderContext struct {
	Event *Event
	Vars  map[string]string // per source-instance vars (e.g. base_url)
}

// CompiledTemplate is a parsed Template ready to execute.
type CompiledTemplate struct {
	title    *template.Template
	body     *template.Template
	priority *template.Template
	extra    map[string]*template.Template
	format   string
}

// Compile parses Title/Body/Priority/Extra. Empty fields stay unset.
func (t Template) Compile() (*CompiledTemplate, error) {
	title, err := parseTemplate("title", t.Title)
	if err != nil {
		return nil, fmt.Errorf("title: %w", err)
	}
	body, err := parseTemplate("body", t.Body)
	if err != nil {
		return nil, fmt.Errorf("body: %w", err)
	}
	priority, err := parseTemplate("priority", t.Priority)
	if err != nil {
		return nil, fmt.Errorf("priority: %w", err)
	}

	var extra map[string]*template.Template
	if len(t.Extra) > 0 {
		extra = make(map[string]*template.Template, len(t.Extra))
		for k, v := range t.Extra {
			tmpl, err := parseTemplate("extra."+k, v)
			if err != nil {
				return nil, fmt.Errorf("extra %q: %w", k, err)
			}
			extra[k] = tmpl
		}
	}

	return &CompiledTemplate{
		title:    title,
		body:     body,
		priority: priority,
		extra:    extra,
		format:   t.Format,
	}, nil
}

// Render builds a Message by compiling and executing this Template.
// Missing map keys fail the render.
func (t Template) Render(ctx RenderContext) (Message, error) {
	c, err := t.Compile()
	if err != nil {
		return Message{}, err
	}
	return c.Render(ctx)
}

// Render builds a Message by executing the compiled templates against ctx.
// Format is copied as-is. Missing map keys fail the render.
func (c *CompiledTemplate) Render(ctx RenderContext) (Message, error) {
	if c == nil {
		return Message{}, fmt.Errorf("render: nil template")
	}
	if ctx.Event == nil {
		return Message{}, fmt.Errorf("render: nil event")
	}
	if ctx.Vars == nil {
		ctx.Vars = map[string]string{}
	}

	title, err := execTemplate(c.title, ctx)
	if err != nil {
		return Message{}, fmt.Errorf("render title: %w", err)
	}
	body, err := execTemplate(c.body, ctx)
	if err != nil {
		return Message{}, fmt.Errorf("render body: %w", err)
	}
	priority, err := execTemplate(c.priority, ctx)
	if err != nil {
		return Message{}, fmt.Errorf("render priority: %w", err)
	}

	var extra map[string]string
	if len(c.extra) > 0 {
		extra = make(map[string]string, len(c.extra))
		for k, tmpl := range c.extra {
			s, err := execTemplate(tmpl, ctx)
			if err != nil {
				return Message{}, fmt.Errorf("render extra %q: %w", k, err)
			}
			extra[k] = s
		}
	}

	return Message{
		Title:    title,
		Body:     body,
		Format:   c.format,
		Priority: priority,
		Extra:    extra,
	}, nil
}

func parseTemplate(name, text string) (*template.Template, error) {
	if text == "" {
		return nil, nil
	}
	return template.New(name).Funcs(templateFuncs()).Option("missingkey=error").Parse(text)
}

func execTemplate(tmpl *template.Template, data any) (string, error) {
	if tmpl == nil {
		return "", nil
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}
