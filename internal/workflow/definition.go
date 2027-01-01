package workflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// DefinitionVersion is the version of a workflow definition: a manifest's
// jobs with what starts them. A manifest without triggers stays Version.
const DefinitionVersion = 2

// Definition is a project's standing workflow. Unlike a queue, which one run
// takes, it stays, and every trigger that fires makes a run of its jobs.
type Definition struct {
	Version int `yaml:"version"`
	// Directory is where the jobs run, an absolute path.
	Directory string `yaml:"directory"`
	// Triggers are what starts a run, any one of them.
	Triggers []Trigger `yaml:"triggers"`
	// Jobs may be empty: nothing runs until some are given.
	Jobs []Job `yaml:"jobs"`
}

// Trigger is one way a run starts. Exactly one kind is set.
type Trigger struct {
	Schedule *Schedule `yaml:"schedule,omitempty"`
}

// Schedule starts runs at a time of day, At, or every Interval. With Once,
// which needs At, it turns off when it has started one.
type Schedule struct {
	At       string `yaml:"at,omitempty"`
	Interval string `yaml:"interval,omitempty"`
	Once     bool   `yaml:"once,omitempty"`
}

// Manifest is the definition's jobs alone, as import takes them.
func (definition Definition) Manifest() Manifest {
	return Manifest{Version: Version, Jobs: definition.Jobs}
}

// DecodeDefinition reads a definition, which is YAML.
func DecodeDefinition(data []byte) (Definition, error) {
	var definition Definition
	if err := decodeYAML(data, "workflow definition", checkDefinitionKeys, &definition); err != nil {
		return Definition{}, err
	}
	if !filepath.IsAbs(definition.Directory) {
		return Definition{}, fmt.Errorf("invalid directory %q: want the absolute path of the directory the jobs run in", definition.Directory)
	}
	if len(definition.Jobs) == 0 {
		return definition, nil
	}
	if err := Validate(definition.Manifest()); err != nil {
		return Definition{}, err
	}
	return definition, nil
}

// checkDefinitionKeys refuses, by name, what the format may take later or
// what a manifest is, before the decoder calls it an unknown field.
func checkDefinitionKeys(root *yaml.Node) error {
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return errors.New("workflow definition is not a mapping")
	}
	mapping := root.Content[0]
	if version := yamlMappingValue(mapping, "version"); version == nil || version.Value != fmt.Sprint(DefinitionVersion) {
		return fmt.Errorf("a workflow definition needs version: %d", DefinitionVersion)
	}
	if yamlMappingValue(mapping, "workflows") != nil {
		return errors.New("workflows is reserved: a project has one workflow for now")
	}
	if yamlMappingValue(mapping, "jobs") == nil {
		return errors.New("jobs is missing: give jobs: [] while there are none yet")
	}
	triggers := yamlMappingValue(mapping, "triggers")
	if triggers == nil || triggers.Kind != yaml.SequenceNode || len(triggers.Content) == 0 {
		return errors.New("triggers must be a list with one trigger, such as - schedule: {at: \"02:00\"}")
	}
	for _, trigger := range triggers.Content {
		if trigger.Kind != yaml.MappingNode || len(trigger.Content) != 2 {
			return errors.New("each trigger must have one key, its kind")
		}
		if kind := trigger.Content[0].Value; kind != "schedule" {
			return fmt.Errorf("unknown trigger %q: only schedule is supported", kind)
		}
		if trigger.Content[1].Kind != yaml.MappingNode {
			return errors.New("the schedule trigger needs at or interval")
		}
	}
	if len(triggers.Content) > 1 {
		return fmt.Errorf("%d triggers are given: only one is supported for now", len(triggers.Content))
	}
	return nil
}

// refuseDefinition says that data is a definition, whose triggers a queue
// cannot hold. What cannot be read is left to the manifest's own decoder.
func refuseDefinition(data []byte, format string) error {
	var given struct {
		Version  any `json:"version" yaml:"version" toml:"version"`
		Triggers any `json:"triggers" yaml:"triggers" toml:"triggers"`
	}
	var err error
	switch strings.ToLower(format) {
	case "json":
		err = json.Unmarshal(data, &given)
	case "yaml", "yml":
		err = yaml.Unmarshal(data, &given)
	case "toml":
		_, err = toml.Decode(string(data), &given)
	}
	if err != nil || given.Triggers == nil && fmt.Sprint(given.Version) != fmt.Sprint(DefinitionVersion) {
		return nil
	}
	return fmt.Errorf("this is a workflow definition, whose triggers a queue cannot hold: it belongs in a project's directory as workflow.yaml; to import its jobs alone, give version: %d without directory and triggers", Version)
}

// EncodeDefinition writes a definition as YAML under header, a comment.
func EncodeDefinition(definition Definition, header string) ([]byte, error) {
	data, err := encodeYAML(definition)
	return append([]byte(header), data...), err
}

// SetSchedule gives the schedule trigger of the definition in data another
// time and leaves the rest, comments included, though not blank lines.
func SetSchedule(data []byte, schedule Schedule) ([]byte, error) {
	if _, err := DecodeDefinition(data); err != nil {
		return nil, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	key, value := "at", schedule.At
	if value == "" {
		key, value = "interval", schedule.Interval
	}
	given := yamlMappingValue(root.Content[0], "triggers").Content[0].Content[1]
	if len(given.Content) == 0 {
		given.Content = []*yaml.Node{{Kind: yaml.ScalarNode}, {Kind: yaml.ScalarNode}}
	}
	// The nodes are kept, and with them the comments on their lines.
	name, setting := given.Content[0], given.Content[1]
	name.SetString(key)
	setting.SetString(value)
	setting.Style = yaml.DoubleQuotedStyle
	given.Content = given.Content[:2]
	if schedule.Once {
		var once, yes yaml.Node
		once.SetString("once")
		yes.Kind, yes.Tag, yes.Value = yaml.ScalarNode, "!!bool", "true"
		given.Content = append(given.Content, &once, &yes)
	}
	return encodeYAMLNode(&root)
}

func encodeYAMLNode(root *yaml.Node) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)
	if err := encoder.Encode(root); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
