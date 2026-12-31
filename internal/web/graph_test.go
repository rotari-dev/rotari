package web

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

// graphJobs expands commands as LoadJobs does, with only what BuildGraph
// reads.
func graphJobs(commands []model.QueuedCommand) []Job {
	matrices := map[string]*Matrix{}
	for _, command := range commands {
		if command.Matrix != nil {
			matrices[command.ID] = &Matrix{GroupID: command.Matrix.GroupID, BaseName: command.Matrix.BaseName}
		}
	}
	var jobs []Job
	for _, spec := range model.QueueToJobs(commands) {
		commandID := spec.ID
		if spec.ArrayGroup != "" {
			commandID = spec.ArrayGroup
		}
		jobs = append(jobs, Job{ID: spec.ID, Name: spec.Name, ArrayTaskID: spec.ArrayTaskID, Matrix: matrices[commandID],
			prerequisites: spec.Prerequisites, finishedPrerequisites: spec.FinishedPrerequisites, arrayGroup: spec.ArrayGroup})
	}
	return jobs
}

func matrixCommands(name string, array *model.ArraySpec, edit func(*model.QueuedCommand), seeds ...string) []model.QueuedCommand {
	var commands []model.QueuedCommand
	for _, seed := range seeds {
		command := model.QueuedCommand{ID: name + seed, Name: name + "-" + seed, Command: []string{"true"}, Array: array,
			Matrix: &model.MatrixSpec{GroupID: "group-" + name, BaseName: name, Dimensions: []model.MatrixDimension{{Name: "SEED", Values: seeds}}, Values: []model.MatrixValue{{Name: "SEED", Value: seed}}}}
		if edit != nil {
			edit(&command)
		}
		commands = append(commands, command)
	}
	return commands
}

// describeGraph writes each node as kind:name(jobs) and each edge as
// from->to, with ~ for finished and its links, if any.
func describeGraph(graph *Graph) (nodes, edges []string) {
	for _, node := range graph.Nodes {
		nodes = append(nodes, fmt.Sprintf("%s:%s(%d)", node.Kind, node.Name, len(node.JobIDs)))
	}
	for _, edge := range graph.Edges {
		arrow := "->"
		if edge.Finished {
			arrow = "~>"
		}
		text := graph.Nodes[edge.From].Name + arrow + graph.Nodes[edge.To].Name
		if edge.Links != nil {
			text += strings.ReplaceAll(fmt.Sprint(edge.Links), "] [", "][")
		}
		edges = append(edges, text)
	}
	return nodes, edges
}

func TestBuildGraph(t *testing.T) {
	plain := func(id, name string, edit func(*model.QueuedCommand)) model.QueuedCommand {
		command := model.QueuedCommand{ID: id, Name: name, Command: []string{"true"}}
		if edit != nil {
			edit(&command)
		}
		return command
	}
	after := func(names ...string) func(*model.QueuedCommand) {
		return func(command *model.QueuedCommand) { command.DependsOn = names }
	}
	afterTask := func(name string) func(*model.QueuedCommand) {
		return func(command *model.QueuedCommand) { command.DependsOnTask = []string{name} }
	}
	array := func(id, name string, edit func(*model.QueuedCommand)) model.QueuedCommand {
		command := plain(id, name, edit)
		command.Array = &model.ArraySpec{First: 1, Last: 2}
		return command
	}
	two := &model.ArraySpec{First: 1, Last: 2}
	tests := []struct {
		name         string
		commands     []model.QueuedCommand
		nodes, edges []string
		unconnected  int
	}{
		{"plain jobs, one unconnected", []model.QueuedCommand{plain("a", "prep", nil), plain("b", "", after("prep")), array("c", "alone", nil)},
			[]string{"job:prep(1)", "job:b(1)"}, []string{"prep->b"}, 2},
		{"whole array", []model.QueuedCommand{array("a", "decode", nil), array("b", "", after("decode"))},
			[]string{"array:decode(2)", "array:b(2)"}, []string{"decode->b"}, 0},
		{"array tasks", []model.QueuedCommand{array("a", "decode", nil), array("b", "score", afterTask("decode"))},
			[]string{"array:decode(2)", "array:score(2)"}, []string{"decode->score[[0 0][1 1]]"}, 0},
		{"matrix members, then the whole matrix whatever its result", append(append(matrixCommands("train", nil, nil, "1", "2"), matrixCommands("eval", nil, afterTask("train"), "1", "2")...),
			plain("r", "report", func(command *model.QueuedCommand) { command.DependsOnFinished = []string{"eval"} })),
			[]string{"matrix:train(2)", "matrix:eval(2)", "job:report(1)"}, []string{"train->eval[[0 0][1 1]]", "eval~>report"}, 0},
		{"matrix of arrays", append(matrixCommands("train", two, nil, "1", "2"), matrixCommands("eval", two, afterTask("train"), "1", "2")...),
			[]string{"matrix:train(4)", "matrix:eval(4)"}, []string{"train->eval[[0 0][1 1][2 2][3 3]]"}, 0},
		{"stage of a job and an array", []model.QueuedCommand{
			plain("a", "x", func(command *model.QueuedCommand) { command.Stage = "first" }),
			array("b", "", func(command *model.QueuedCommand) { command.Stage = "first" }),
			plain("c", "z", after("first"))},
			[]string{"job:x(1)", "array:b(2)", "job:z(1)"}, []string{"x->z", "b->z"}, 0},
		{"one member, and a cycle only the folded graph has", append(matrixCommands("train", nil, func(command *model.QueuedCommand) {
			if command.ID == "train2" {
				command.DependsOn = []string{"check"}
			}
		}, "1", "2"), plain("c", "check", after("train-1"))),
			[]string{"matrix:train(2)", "job:check(1)"}, []string{"check->train[[0 1]]", "train->check[[0 0]]"}, 0},
		{"inside one matrix", matrixCommands("train", nil, func(command *model.QueuedCommand) {
			if command.ID == "train2" {
				command.DependsOn = []string{"train-1"}
			}
		}, "1", "2"), []string{"matrix:train(2)"}, []string{"train->train[[0 1]]"}, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := BuildGraph(graphJobs(test.commands))
			if graph == nil {
				t.Fatal("BuildGraph = nil")
			}
			nodes, edges := describeGraph(graph)
			if !reflect.DeepEqual(nodes, test.nodes) || !reflect.DeepEqual(edges, test.edges) || graph.Unconnected != test.unconnected {
				t.Errorf("BuildGraph = %q %q unconnected %d, want %q %q %d", nodes, edges, graph.Unconnected, test.nodes, test.edges, test.unconnected)
			}
		})
	}
	if graph := BuildGraph(graphJobs([]model.QueuedCommand{plain("a", "x", nil), array("b", "y", nil)})); graph != nil {
		t.Errorf("BuildGraph without dependencies = %+v, want nil", graph)
	}
}
