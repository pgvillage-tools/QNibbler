// Package connlist keeps the saved connections: connections.json in the data
// folder, shared by every user of the computer. It never holds a password
// (each user keeps his own ~/.pgpass), only where to connect, a name, a
// colour and whether it is a production server (always read-only).
package connlist

import (
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Conn is one saved connection.
type Conn struct {
	Name       string `json:"name"`
	Host       string `json:"host,omitempty"`
	Port       string `json:"port,omitempty"`
	Database   string `json:"database,omitempty"`
	User       string `json:"user,omitempty"`
	SSLMode    string `json:"sslmode,omitempty"`
	Color      string `json:"color,omitempty"` // see Colors; "" = none
	Production bool   `json:"production,omitempty"`
}

// Colors are the colours a connection can have, in the order of the choice.
var Colors = []struct {
	Name string
	RGB  color.NRGBA
}{
	{"none", color.NRGBA{}},
	{"green", color.NRGBA{0x2e, 0x9d, 0x62, 0xff}},
	{"blue", color.NRGBA{0x02, 0x6e, 0x9f, 0xff}},
	{"orange", color.NRGBA{0xe3, 0x9b, 0x1b, 0xff}},
	{"red", color.NRGBA{0xd6, 0x4e, 0x5b, 0xff}},
	{"purple", color.NRGBA{0x8e, 0x6b, 0xc8, 0xff}},
}

// ColorNames lists the colour names for a choice.
func ColorNames() []string {
	var n []string
	for _, c := range Colors {
		n = append(n, c.Name)
	}
	return n
}

// RGB gives the colour of a connection; ok is false for none or unknown.
func (c Conn) RGB() (color.NRGBA, bool) {
	for _, k := range Colors {
		if k.Name != "none" && strings.EqualFold(k.Name, c.Color) {
			return k.RGB, true
		}
	}
	return color.NRGBA{}, false
}

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func defPort(p string) string {
	if strings.TrimSpace(p) == "" {
		return "5432"
	}
	return strings.TrimSpace(p)
}

// Same reports whether two connections go to the same place (host, port,
// database and user; an empty port is 5432).
func (c Conn) Same(o Conn) bool {
	return norm(c.Host) == norm(o.Host) && defPort(c.Port) == defPort(o.Port) &&
		strings.TrimSpace(c.Database) == strings.TrimSpace(o.Database) &&
		strings.TrimSpace(c.User) == strings.TrimSpace(o.User)
}

// List is the set of saved connections, sorted by name.
type List struct {
	Conns []Conn
	path  string
	perm  os.FileMode
}

// Load reads the file; a missing file is an empty list.
func Load(path string, perm os.FileMode) (*List, error) {
	l := &List{path: path, perm: perm}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal(data, &l.Conns); err != nil {
		return l, fmt.Errorf("%s: %w", path, err)
	}
	l.sort()
	return l, nil
}

func (l *List) sort() {
	sort.SliceStable(l.Conns, func(i, j int) bool { return norm(l.Conns[i].Name) < norm(l.Conns[j].Name) })
}

// Names lists the names, sorted.
func (l *List) Names() []string {
	var n []string
	for _, c := range l.Conns {
		n = append(n, c.Name)
	}
	return n
}

// Get finds a connection by name (case-insensitive).
func (l *List) Get(name string) (Conn, bool) {
	for _, c := range l.Conns {
		if norm(c.Name) == norm(name) {
			return c, true
		}
	}
	return Conn{}, false
}

// Find gives the saved connection that goes to the same place as c.
func (l *List) Find(c Conn) (Conn, bool) {
	for _, s := range l.Conns {
		if s.Same(c) {
			return s, true
		}
	}
	return Conn{}, false
}

// Put adds or replaces (same name) a connection and saves the file.
func (l *List) Put(c Conn) error {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return errors.New("a saved connection needs a name")
	}
	if c.Color == "none" {
		c.Color = ""
	}
	for i := range l.Conns {
		if norm(l.Conns[i].Name) == norm(c.Name) {
			l.Conns[i] = c
			return l.save()
		}
	}
	l.Conns = append(l.Conns, c)
	l.sort()
	return l.save()
}

// Delete removes a connection by name and saves the file.
func (l *List) Delete(name string) error {
	for i := range l.Conns {
		if norm(l.Conns[i].Name) == norm(name) {
			l.Conns = append(l.Conns[:i], l.Conns[i+1:]...)
			return l.save()
		}
	}
	return nil
}

func (l *List) save() error {
	data, err := json.MarshalIndent(l.Conns, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(l.path), ".qnibbler-connections-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), l.perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), l.path)
}
