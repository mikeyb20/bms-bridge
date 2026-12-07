// Package config loads a directory of device-map YAML files, validates each
// against contracts/device-map.schema.json, then checks what a schema can't
// (cross-references, address widths, endpoint sharing), and builds typed
// maps. `bridge validate` and `bridge run` use the same Load, so a file that
// passes validate is exactly a file the bridge will start with (design/15 S9).
//
// Load never opens a network connection.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // distroless has no zoneinfo; embed it so timezones resolve

	"go.yaml.in/yaml/v3"

	"github.com/mikeyb20/bms-bridge/internal/driver"
)

// Defaults for optional fields. Assumed values are marked in the learn page.
const (
	DefaultMaxConns = 1
	DefaultTimeout  = time.Second // [ASSUMED] typical gateway answer is < 200 ms
	DefaultMaxGap   = 0           // never read an unmapped address unless told to
)

// ReservedAlarmTypes are built-in alarm types; a rule id may not reuse one
// (D-37).
var ReservedAlarmTypes = []string{
	"comm_loss", "data_quality", "chattering", "monitoring_offline", "clock_skew",
	"shelve", "unshelve", "reconcile", "notify_rejected",
}

// reservedPoints are point names the bridge itself uses (03-technical).
var reservedPoints = []string{"_link", "_device", "_bridge"}

// Config is everything loaded from one directory.
type Config struct {
	Dir       string
	Files     []string
	Devices   []*Device
	Endpoints []*Endpoint // sorted by site then id
	Hash      string      // sha256 over file names and contents, for logs and /status (C8)
}

// Device is one device map file.
type Device struct {
	File       string
	ID         string
	Site       string
	AssetID    string
	Location   string
	Family     string
	AccessTier string
	Driver     string
	Endpoint   *Endpoint
	UnitID     driver.UnitID
	Poll       Poll
	Encoding   Encoding
	Priorities map[string]string // cmms_priority_map
	Timezone   *time.Location    // nil: use the bridge default_timezone
	Points     []*Point
	Alarms     []*Alarm
	LinkHealth *LinkHealth
}

// Key is the device's identity, "site/device".
func (d *Device) Key() string { return d.Site + "/" + d.ID }

// Endpoint is one gateway or controller address shared by its devices.
type Endpoint struct {
	Site    string
	Driver  string // every device on one endpoint speaks the same protocol
	Config  driver.EndpointConfig
	Devices []*Device
	file    string // first file that declared it, for error messages
}

// Poll is a device's polling settings.
type Poll struct {
	Interval time.Duration
	MaxGap   int
}

// Encoding is the device's byte and word order for multi-byte values.
type Encoding struct {
	ByteOrder string // big | little
	WordOrder string // big | little
}

// Point is one named value read from the device.
type Point struct {
	ID        string
	Name      string
	Group     string        // "" for top-level points
	Interval  time.Duration // device poll interval or the group's override
	Table     driver.Table
	Address   uint16
	Type      string // bool | int16 | uint16 | int32 | uint32 | float32
	Bit       *int
	Units     string
	Scale     float64
	Offset    float64
	Invert    bool
	Range     *Range
	RawMin    *float64
	RawMax    *float64
	RawTolPct float64 // raw_tolerance_pct, default 2.5 (D-41)
	States    map[int]string
	Subsys    string
	Tags      []string
}

// Width is the number of bits or registers the point occupies.
func (p *Point) Width() uint16 {
	switch p.Type {
	case "int32", "uint32", "float32":
		return 2
	}
	return 1
}

// DefaultRawTolerancePct is the contract default for raw_tolerance_pct
// (D-41: 2.5 % [ASSUMED], in the spirit of NAMUR NE43).
const DefaultRawTolerancePct = 2.5

// Range is an engineering-unit plausibility range.
type Range struct {
	Min, Max *float64
}

// Alarm is one rule as written. Kind-specific parameters stay in Raw until
// the alarm engine compiles them (M-07, D-36).
type Alarm struct {
	ID           string
	Kind         string
	Point        string
	Points       map[string]string
	Priority     string
	OnDelay      time.Duration
	OffDelay     time.Duration
	WorkOrder    bool
	Shelvable    bool
	SuppressedBy []string
	Raw          map[string]any
}

// LinkHealth names the point that proves a gateway's link to its controller.
type LinkHealth struct {
	Point   string
	Kind    string // bit | counter
	Timeout time.Duration
}

// FieldError names the file and the field (JSON pointer) that is wrong
// (AC-06).
type FieldError struct {
	File string
	Path string
	Msg  string
}

func (e *FieldError) Error() string {
	if e.Path == "" {
		return e.File + ": " + e.Msg
	}
	return e.File + ": " + e.Path + ": " + e.Msg
}

// Errors is every problem found in a load. Load reports all of them, not just
// the first, so one validate run lists everything to fix.
type Errors []error

func (es Errors) Error() string {
	lines := make([]string, len(es))
	for i, e := range es {
		lines[i] = e.Error()
	}
	return strings.Join(lines, "\n")
}

// Load reads every *.yaml / *.yml file directly in dir.
func Load(dir string) (*Config, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("config dir: %w", err)
	}
	var files []string
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if e.Type().IsRegular() && (ext == ".yaml" || ext == ".yml") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("config dir %s: no device map files (*.yaml, *.yml)", dir)
	}

	cfg := &Config{Dir: dir, Files: files}
	var errs Errors
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		fmt.Fprintf(h, "%s\x00%d\x00", filepath.Base(f), len(data))
		h.Write(data)
		dev, ferrs := loadFile(f, data)
		errs = append(errs, ferrs...)
		if dev != nil {
			cfg.Devices = append(cfg.Devices, dev)
		}
	}
	cfg.Hash = "sha256:" + hex.EncodeToString(h.Sum(nil))
	errs = append(errs, linkEndpoints(cfg)...)
	if len(errs) > 0 {
		return nil, errs
	}
	return cfg, nil
}

// raw mirrors the YAML. The schema has already checked shapes and enums
// before this is decoded, so the typed pass only converts.
type rawFile struct {
	SchemaVersion int         `yaml:"schema_version"`
	Device        rawDevice   `yaml:"device"`
	Points        []rawEntry  `yaml:"points"`
	Alarms        []yaml.Node `yaml:"alarms"`
	LinkHealth    *struct {
		Point   string `yaml:"point"`
		Kind    string `yaml:"kind"`
		Timeout string `yaml:"timeout"`
	} `yaml:"link_health"`
}

type rawDevice struct {
	ID         string `yaml:"id"`
	Site       string `yaml:"site"`
	AssetID    string `yaml:"asset_id"`
	Location   string `yaml:"location"`
	Family     string `yaml:"family"`
	AccessTier string `yaml:"access_tier"`
	Driver     string `yaml:"driver"`
	Endpoint   struct {
		ID            string `yaml:"id"`
		Address       string `yaml:"address"`
		MaxConns      int    `yaml:"max_conns"`
		MinRequestGap string `yaml:"min_request_gap"`
		Timeout       string `yaml:"timeout"`
	} `yaml:"endpoint"`
	UnitID *int `yaml:"unit_id"`
	Poll   struct {
		Interval string `yaml:"interval"`
		MaxGap   *int   `yaml:"max_gap"`
	} `yaml:"poll"`
	Encoding struct {
		ByteOrder string `yaml:"byte_order"`
		WordOrder string `yaml:"word_order"`
	} `yaml:"encoding"`
	PriorityMap map[string]string `yaml:"cmms_priority_map"`
	Timezone    string            `yaml:"timezone"`
}

type rawPoint struct {
	ID     string `yaml:"id"`
	Name   string `yaml:"name"`
	Source struct {
		Table   string `yaml:"table"`
		Address int    `yaml:"address"`
		Type    string `yaml:"type"`
		Bit     *int   `yaml:"bit"`
	} `yaml:"source"`
	Units  string   `yaml:"units"`
	Scale  *float64 `yaml:"scale"`
	Offset float64  `yaml:"offset"`
	Invert bool     `yaml:"invert"`
	Range  *struct {
		Min *float64 `yaml:"min"`
		Max *float64 `yaml:"max"`
	} `yaml:"range"`
	RawMin    *float64          `yaml:"raw_min"`
	RawMax    *float64          `yaml:"raw_max"`
	RawTolPct *float64          `yaml:"raw_tolerance_pct"`
	States    map[string]string `yaml:"states"`
	Subsystem string            `yaml:"subsystem"`
	Tags      []string          `yaml:"tags"`
}

// rawEntry is a point or a group of points (schema oneOf).
type rawEntry struct {
	rawPoint `yaml:",inline"`
	Group    string     `yaml:"group"`
	Poll     string     `yaml:"poll"`
	Points   []rawPoint `yaml:"points"`
}

type rawAlarm struct {
	ID           string            `yaml:"id"`
	Kind         string            `yaml:"kind"`
	Point        string            `yaml:"point"`
	Points       map[string]string `yaml:"points"`
	Priority     string            `yaml:"priority"`
	OnDelay      string            `yaml:"on_delay"`
	OffDelay     string            `yaml:"off_delay"`
	WorkOrder    *bool             `yaml:"work_order"`
	Shelvable    *bool             `yaml:"shelvable"`
	SuppressedBy []string          `yaml:"suppressed_by"`
}

func loadFile(file string, data []byte) (*Device, []error) {
	var doc any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, []error{&FieldError{File: file, Msg: "YAML: " + err.Error()}}
	}
	doc = normalize(doc)
	if errs := validateSchema(file, doc); len(errs) > 0 {
		return nil, errs
	}
	var rf rawFile
	if err := yaml.Unmarshal(data, &rf); err != nil {
		return nil, []error{&FieldError{File: file, Msg: "YAML: " + err.Error()}}
	}
	return build(file, &rf)
}

// normalize turns YAML maps with non-string keys (states: {0: idle}) into
// string-keyed maps, which is what JSON and the schema expect.
func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			t[k] = normalize(x)
		}
		return t
	case map[any]any:
		m := make(map[string]any, len(t))
		for k, x := range t {
			m[fmt.Sprint(k)] = normalize(x)
		}
		return m
	case []any:
		for i, x := range t {
			t[i] = normalize(x)
		}
		return t
	}
	return v
}

func build(file string, rf *rawFile) (*Device, []error) {
	var errs []error
	bad := func(path, format string, args ...any) {
		errs = append(errs, &FieldError{File: file, Path: path, Msg: fmt.Sprintf(format, args...)})
	}
	dur := func(path, s string, def time.Duration, positive bool) time.Duration {
		if s == "" {
			return def
		}
		d, err := time.ParseDuration(s)
		if err != nil {
			bad(path, "bad duration %q", s)
			return def
		}
		if positive && d <= 0 {
			bad(path, "must be greater than 0")
		}
		return d
	}

	rd := rf.Device
	d := &Device{
		File: file, ID: rd.ID, Site: rd.Site, AssetID: rd.AssetID, Location: rd.Location,
		Family: rd.Family, AccessTier: rd.AccessTier, Driver: rd.Driver, Priorities: rd.PriorityMap,
	}
	if d.AccessTier == "" {
		d.AccessTier = "gateway"
	}
	if _, ok := driver.Lookup(d.Driver); !ok {
		bad("/device/driver", "driver %q is not built into this bridge (available: %s)", d.Driver, strings.Join(driver.Names(), ", "))
	}

	ep := &Endpoint{Site: d.Site, Driver: d.Driver, file: file, Config: driver.EndpointConfig{
		ID:            rd.Endpoint.ID,
		Address:       rd.Endpoint.Address,
		MaxConns:      rd.Endpoint.MaxConns,
		MinRequestGap: dur("/device/endpoint/min_request_gap", rd.Endpoint.MinRequestGap, 0, false),
		Timeout:       dur("/device/endpoint/timeout", rd.Endpoint.Timeout, DefaultTimeout, true),
	}}
	if ep.Config.ID == "" {
		ep.Config.ID = d.ID
	}
	if ep.Config.MaxConns == 0 {
		ep.Config.MaxConns = DefaultMaxConns
	}
	if _, port, err := splitHostPort(ep.Config.Address); err != nil {
		bad("/device/endpoint/address", "%q: want host:port (%v)", ep.Config.Address, err)
	} else if port == "" {
		bad("/device/endpoint/address", "%q: missing port", ep.Config.Address)
	}
	d.Endpoint = ep

	if rd.UnitID != nil {
		d.UnitID = driver.UnitID(*rd.UnitID)
	} else {
		d.UnitID = 1 // [ASSUMED] common default for a single device on its own address
	}
	d.Poll.Interval = dur("/device/poll/interval", rd.Poll.Interval, 0, true)
	d.Poll.MaxGap = DefaultMaxGap
	if rd.Poll.MaxGap != nil {
		d.Poll.MaxGap = *rd.Poll.MaxGap
	}
	d.Encoding = Encoding{ByteOrder: orDefault(rd.Encoding.ByteOrder, "big"), WordOrder: orDefault(rd.Encoding.WordOrder, "big")}
	if rd.Timezone != "" {
		loc, err := time.LoadLocation(rd.Timezone)
		if err != nil {
			bad("/device/timezone", "unknown IANA time zone %q", rd.Timezone)
		}
		d.Timezone = loc
	}

	// Points, flattening groups.
	ids := map[string]string{} // point id -> JSON path of first use
	addPoint := func(path string, rp rawPoint, group string, interval time.Duration) {
		p := &Point{
			ID: rp.ID, Name: rp.Name, Group: group, Interval: interval, Address: uint16(rp.Source.Address),
			Type: rp.Source.Type, Bit: rp.Source.Bit, Units: rp.Units, Scale: 1, Offset: rp.Offset,
			Invert: rp.Invert, RawMin: rp.RawMin, RawMax: rp.RawMax, Subsys: rp.Subsystem, Tags: rp.Tags,
		}
		if rp.Scale != nil {
			p.Scale = *rp.Scale
		}
		p.RawTolPct = DefaultRawTolerancePct
		if rp.RawTolPct != nil {
			p.RawTolPct = *rp.RawTolPct
		}
		if rp.Range != nil {
			p.Range = &Range{Min: rp.Range.Min, Max: rp.Range.Max}
		}
		tbl, err := driver.ParseTable(rp.Source.Table)
		if err != nil {
			bad(path+"/source/table", "%v", err)
		}
		p.Table = tbl
		if prev, dup := ids[p.ID]; dup {
			bad(path+"/id", "point id %q already used at %s", p.ID, prev)
		}
		ids[p.ID] = path
		for _, r := range reservedPoints {
			if p.ID == r {
				bad(path+"/id", "%q is reserved for the bridge", p.ID)
			}
		}
		switch {
		case tbl.IsBits() && p.Type != "bool":
			bad(path+"/source/type", "%s table holds single bits; type must be bool, not %s", tbl, p.Type)
		case !tbl.IsBits() && p.Type == "bool" && p.Bit == nil:
			bad(path+"/source/bit", "a bool in a %s register needs bit: 0-15", tbl)
		case p.Bit != nil && (tbl.IsBits() || p.Type != "bool"):
			bad(path+"/source/bit", "bit: is only for bool points in holding or input registers")
		}
		if end := int(p.Address) + int(p.Width()); end > 65536 {
			bad(path+"/source/address", "%s at %d needs %d registers and runs past 65535", p.Type, p.Address, p.Width())
		}
		if p.Scale == 0 {
			bad(path+"/scale", "scale 0 would zero every reading")
		}
		if p.Range != nil && p.Range.Min != nil && p.Range.Max != nil && *p.Range.Min >= *p.Range.Max {
			bad(path+"/range", "min must be below max")
		}
		// D-41: raw_min/raw_max scale a raw count onto range (4-20 mA
		// style) and replace scale/offset. The contract schema enforces
		// this from the D-41 sync; checked here too so an older embedded
		// schema can't let a half-defined span through.
		if rp.RawMin != nil || rp.RawMax != nil {
			switch {
			case rp.RawMin == nil || rp.RawMax == nil:
				bad(path, "raw_min and raw_max go together")
			case *rp.RawMin >= *rp.RawMax:
				bad(path+"/raw_min", "raw_min must be below raw_max")
			case p.Range == nil || p.Range.Min == nil || p.Range.Max == nil:
				bad(path+"/range", "raw_min/raw_max scale onto range, so range needs min and max")
			case rp.Scale != nil || rp.Offset != 0:
				bad(path, "raw_min/raw_max replace scale and offset; use one or the other")
			}
		}
		if len(rp.States) > 0 {
			p.States = map[int]string{}
			for k, v := range rp.States {
				var n int
				if _, err := fmt.Sscan(k, &n); err != nil {
					bad(path+"/states", "state key %q is not a number", k)
					continue
				}
				p.States[n] = v
			}
		}
		d.Points = append(d.Points, p)
	}
	for i, e := range rf.Points {
		path := fmt.Sprintf("/points/%d", i)
		if e.Group == "" {
			addPoint(path, e.rawPoint, "", d.Poll.Interval)
			continue
		}
		interval := dur(path+"/poll", e.Poll, d.Poll.Interval, true)
		for j, rp := range e.Points {
			addPoint(fmt.Sprintf("%s/points/%d", path, j), rp, e.Group, interval)
		}
	}

	// Alarms.
	alarmIDs := map[string]string{}
	for i, node := range rf.Alarms {
		path := fmt.Sprintf("/alarms/%d", i)
		var ra rawAlarm
		var all map[string]any
		if err := node.Decode(&ra); err != nil {
			bad(path, "%v", err)
			continue
		}
		_ = node.Decode(&all)
		a := &Alarm{
			ID: ra.ID, Kind: ra.Kind, Point: ra.Point, Points: ra.Points, Priority: ra.Priority,
			OnDelay:      dur(path+"/on_delay", ra.OnDelay, 0, false),
			OffDelay:     dur(path+"/off_delay", ra.OffDelay, 0, false),
			WorkOrder:    ra.WorkOrder == nil || *ra.WorkOrder,
			Shelvable:    ra.Shelvable == nil || *ra.Shelvable,
			SuppressedBy: ra.SuppressedBy, Raw: all,
		}
		if prev, dup := alarmIDs[a.ID]; dup {
			bad(path+"/id", "alarm id %q already used at %s", a.ID, prev)
		}
		alarmIDs[a.ID] = path
		if isReserved(a.ID) {
			bad(path+"/id", "%q is a built-in alarm type and can't be a rule id (D-37)", a.ID)
		}
		if a.Point != "" {
			if _, ok := ids[a.Point]; !ok {
				bad(path+"/point", "unknown point %q", a.Point)
			}
		}
		roles := make([]string, 0, len(a.Points))
		for role := range a.Points {
			roles = append(roles, role)
		}
		sort.Strings(roles)
		for _, role := range roles {
			if _, ok := ids[a.Points[role]]; !ok {
				bad(path+"/points/"+role, "unknown point %q", a.Points[role])
			}
		}
		d.Alarms = append(d.Alarms, a)
	}
	for i, a := range d.Alarms {
		for j, s := range a.SuppressedBy {
			if _, ok := alarmIDs[s]; !ok && !isReserved(s) {
				bad(fmt.Sprintf("/alarms/%d/suppressed_by/%d", i, j), "unknown alarm %q", s)
			}
		}
	}

	if lh := rf.LinkHealth; lh != nil {
		d.LinkHealth = &LinkHealth{Point: lh.Point, Kind: lh.Kind, Timeout: dur("/link_health/timeout", lh.Timeout, 0, lh.Kind == "counter")}
		if _, ok := ids[lh.Point]; !ok {
			bad("/link_health/point", "unknown point %q", lh.Point)
		}
	}

	if len(errs) > 0 {
		return nil, errs
	}
	return d, nil
}

// linkEndpoints groups devices by endpoint and enforces the sharing rules
// (rev 4.3 S2, AC-40): one id per address, one address and one set of
// settings per id, one device per unit id, one file per device.
func linkEndpoints(cfg *Config) []error {
	var errs []error
	byKey := map[string]*Endpoint{}  // site/endpoint-id
	byAddr := map[string]*Endpoint{} // normalized address
	devices := map[string]*Device{}  // site/device
	units := map[string]*Device{}    // site/endpoint-id/unit
	for _, d := range cfg.Devices {
		if prev, dup := devices[d.Key()]; dup {
			errs = append(errs, &FieldError{File: d.File, Path: "/device/id", Msg: fmt.Sprintf("device %s is also defined in %s", d.Key(), prev.File)})
			continue
		}
		devices[d.Key()] = d

		ep := d.Endpoint
		key := d.Site + "/" + ep.Config.ID
		addr := strings.ToLower(ep.Config.Address)
		if other, ok := byAddr[addr]; ok && (other.Site+"/"+other.Config.ID) != key {
			errs = append(errs, &FieldError{File: d.File, Path: "/device/endpoint/id", Msg: fmt.Sprintf(
				"address %s is endpoint %q here but %s/%s in %s; devices behind one gateway must share one endpoint id",
				ep.Config.Address, ep.Config.ID, other.Site, other.Config.ID, other.file)})
			continue
		}
		if shared, ok := byKey[key]; ok {
			diff := endpointDiff(shared.Config, ep.Config)
			if shared.Driver != ep.Driver {
				diff = strings.TrimPrefix(diff+"; driver "+shared.Driver+" vs "+ep.Driver, "; ")
			}
			if diff != "" {
				errs = append(errs, &FieldError{File: d.File, Path: "/device/endpoint", Msg: fmt.Sprintf(
					"endpoint %q differs from its definition in %s: %s", ep.Config.ID, shared.file, diff)})
				continue
			}
			d.Endpoint = shared
			ep = shared
		} else {
			byKey[key] = ep
			byAddr[addr] = ep
			cfg.Endpoints = append(cfg.Endpoints, ep)
		}
		ukey := fmt.Sprintf("%s/%d", key, d.UnitID)
		if other, ok := units[ukey]; ok {
			errs = append(errs, &FieldError{File: d.File, Path: "/device/unit_id", Msg: fmt.Sprintf(
				"unit %d on endpoint %q is already device %s in %s", d.UnitID, ep.Config.ID, other.Key(), other.File)})
			continue
		}
		units[ukey] = d
		ep.Devices = append(ep.Devices, d)
	}
	sort.Slice(cfg.Endpoints, func(i, j int) bool {
		a, b := cfg.Endpoints[i], cfg.Endpoints[j]
		if a.Site != b.Site {
			return a.Site < b.Site
		}
		return a.Config.ID < b.Config.ID
	})
	return errs
}

func endpointDiff(a, b driver.EndpointConfig) string {
	var d []string
	if !strings.EqualFold(a.Address, b.Address) {
		d = append(d, fmt.Sprintf("address %s vs %s", a.Address, b.Address))
	}
	if a.MaxConns != b.MaxConns {
		d = append(d, fmt.Sprintf("max_conns %d vs %d", a.MaxConns, b.MaxConns))
	}
	if a.MinRequestGap != b.MinRequestGap {
		d = append(d, fmt.Sprintf("min_request_gap %v vs %v", a.MinRequestGap, b.MinRequestGap))
	}
	if a.Timeout != b.Timeout {
		d = append(d, fmt.Sprintf("timeout %v vs %v", a.Timeout, b.Timeout))
	}
	return strings.Join(d, "; ")
}

func isReserved(alarmType string) bool {
	for _, r := range ReservedAlarmTypes {
		if r == alarmType {
			return true
		}
	}
	return false
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// splitHostPort is net.SplitHostPort without importing net, to make it
// obvious that config never dials.
func splitHostPort(addr string) (host, port string, err error) {
	i := strings.LastIndexByte(addr, ':')
	if i < 0 {
		return "", "", errors.New("missing port")
	}
	host, port = addr[:i], addr[i+1:]
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	if host == "" {
		return "", "", errors.New("missing host")
	}
	for _, c := range port {
		if c < '0' || c > '9' {
			return "", "", fmt.Errorf("port %q is not a number", port)
		}
	}
	return host, port, nil
}
