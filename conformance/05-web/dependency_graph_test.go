package web

import (
	"encoding/json"
	"net/url"
	"reflect"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// GET /api/run gives a run's dependencies folded to one node per job, array,
// or matrix, with job pairs only where not every job waits for every other.
func TestRunDetailGivesTheDependencyGraph(t *testing.T) {
	covers(t, "WEB-107")
	type node struct {
		Kind   string   `json:"kind"`
		Name   string   `json:"name"`
		JobIDs []string `json:"job_ids"`
	}
	type edge struct {
		From     int      `json:"from"`
		To       int      `json:"to"`
		Finished bool     `json:"finished"`
		Links    [][2]int `json:"links"`
	}
	type runDetail struct {
		Jobs []struct {
			ID string `json:"id"`
		} `json:"jobs"`
		Graph *struct {
			Nodes       []node `json:"nodes"`
			Edges       []edge `json:"edges"`
			Unconnected int    `json:"unconnected"`
		} `json:"graph"`
	}
	e := support.NewEnv(t)
	for _, args := range [][]string{
		{"--job-name", "prepare", "--", "true"},
		{"--job-name", "train", "--depends-on", "prepare", "--matrix", "SEED=1,2", "--", "true"},
		{"--job-name", "eval", "--depends-on-task", "train", "--matrix", "SEED=1,2", "--", "true"},
		{"--job-name", "decode", "--depends-on-finished", "eval", "--array", "1-2", "--", "true"},
		{"--job-name", "alone", "--", "true"},
	} {
		e.MustRotari(append([]string{"add", "-p", "linked"}, args...)...)
	}
	e.MustRotari("add", "-p", "plain", "--job-name", "only", "--", "true")
	e.MustRotari("run", "-p", "linked", "--quiet")
	e.MustRotari("run", "-p", "plain", "--quiet")
	base := e.StartWeb()
	read := func(project string) runDetail {
		query := url.Values{"project_name": {project}, "run_id": {e.LastRunID(project)}}
		response := e.HTTPGet(base + "/api/run?" + query.Encode())
		if response.Status != 200 {
			t.Fatalf("GET /api/run?%s = %d %s", query.Encode(), response.Status, response.Body)
		}
		var run runDetail
		if err := json.Unmarshal([]byte(response.Body), &run); err != nil {
			t.Fatal(err)
		}
		return run
	}
	linked := read("linked")
	if linked.Graph == nil {
		t.Fatal("the run has no graph")
	}
	id := func(index int) string { return linked.Jobs[index].ID }
	nodes := []node{
		{"job", "prepare", []string{id(0)}},
		{"matrix", "train", []string{id(1), id(2)}},
		{"matrix", "eval", []string{id(3), id(4)}},
		{"array", "decode", []string{id(5), id(6)}},
	}
	edges := []edge{{From: 0, To: 1}, {From: 1, To: 2, Links: [][2]int{{0, 0}, {1, 1}}}, {From: 2, To: 3, Finished: true}}
	if !reflect.DeepEqual(linked.Graph.Nodes, nodes) || !reflect.DeepEqual(linked.Graph.Edges, edges) || linked.Graph.Unconnected != 1 {
		t.Errorf("graph = %+v, want nodes %+v, edges %+v, and 1 unconnected job", *linked.Graph, nodes, edges)
	}
	if plain := read("plain"); plain.Graph != nil {
		t.Errorf("a run without dependencies has the graph %+v", *plain.Graph)
	}
}
