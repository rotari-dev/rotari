package web

import (
	"fmt"
	"strings"
)

// Graph is a run's dependencies for the run page, folded to what the user
// added: a plain job, a whole array, or a whole matrix is one node.
type Graph struct {
	// Nodes are the nodes with a dependency, in the jobs' order.
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
	// Unconnected counts the jobs left out because nothing they belong to
	// has a dependency.
	Unconnected int `json:"unconnected,omitempty"`
}

// Kinds of GraphNode. A matrix of arrays is a matrix.
const (
	GraphJob    = "job"
	GraphArray  = "array"
	GraphMatrix = "matrix"
)

type GraphNode struct {
	// ID is the job's, the array's, or the matrix group's ID.
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	JobIDs []string `json:"job_ids"`
}

// GraphEdge says that jobs of To wait for jobs of From. From and To are
// indexes of Nodes, equal for a dependency inside one node.
type GraphEdge struct {
	From int `json:"from"`
	To   int `json:"to"`
	// Finished is set when From's jobs only need to finish, whatever their
	// result.
	Finished bool `json:"finished,omitempty"`
	// Links are the pairs of indexes into From's and To's JobIDs that depend
	// on each other. It is empty when every job of To waits for every job of
	// From, which would otherwise take a pair for each combination.
	Links [][2]int `json:"links,omitempty"`
}

// BuildGraph folds the prerequisites that model.QueueToJobs resolved for
// jobs. It returns nil when no job has one.
func BuildGraph(jobs []Job) *Graph {
	type place struct{ node, job int }
	nodes := make([]GraphNode, 0)
	nodeIndex := make(map[[2]string]int)
	places := make(map[string]place, len(jobs))
	for _, job := range jobs {
		node := graphNodeOf(job)
		key := [2]string{node.Kind, node.ID}
		index, ok := nodeIndex[key]
		if !ok {
			index = len(nodes)
			nodeIndex[key] = index
			nodes = append(nodes, node)
		}
		places[job.ID] = place{index, len(nodes[index].JobIDs)}
		nodes[index].JobIDs = append(nodes[index].JobIDs, job.ID)
	}

	type edgeKey struct {
		from, to int
		finished bool
	}
	edges := make([]GraphEdge, 0)
	edgeIndex := make(map[edgeKey]int)
	connected := make([]bool, len(nodes))
	add := func(job Job, prerequisites []string, finished bool) {
		to := places[job.ID]
		for _, id := range prerequisites {
			from, ok := places[id]
			if !ok {
				continue
			}
			key := edgeKey{from.node, to.node, finished}
			index, ok := edgeIndex[key]
			if !ok {
				index = len(edges)
				edgeIndex[key] = index
				edges = append(edges, GraphEdge{From: from.node, To: to.node, Finished: finished})
			}
			edges[index].Links = append(edges[index].Links, [2]int{from.job, to.job})
			connected[from.node], connected[to.node] = true, true
		}
	}
	for _, job := range jobs {
		add(job, job.prerequisites, false)
		add(job, job.finishedPrerequisites, true)
	}
	if len(edges) == 0 {
		return nil
	}

	graph := &Graph{}
	kept := make([]int, len(nodes))
	for index, node := range nodes {
		if !connected[index] {
			graph.Unconnected += len(node.JobIDs)
			continue
		}
		kept[index] = len(graph.Nodes)
		graph.Nodes = append(graph.Nodes, node)
	}
	for _, edge := range edges {
		// Prerequisites holds each job once, so the count alone tells that
		// every pair is there.
		if len(edge.Links) == len(nodes[edge.From].JobIDs)*len(nodes[edge.To].JobIDs) {
			edge.Links = nil
		}
		edge.From, edge.To = kept[edge.From], kept[edge.To]
		graph.Edges = append(graph.Edges, edge)
	}
	return graph
}

// graphNodeOf is the node job belongs to, without its jobs.
func graphNodeOf(job Job) GraphNode {
	name := job.Name
	if job.arrayGroup != "" && job.ArrayTaskID != nil {
		// A task of a named array is NAME[TASK] (model.QueueToJobs).
		base, named := strings.CutSuffix(name, fmt.Sprintf("[%d]", *job.ArrayTaskID))
		if !named {
			base = ""
		}
		name = base
	}
	node := GraphNode{ID: job.ID, Kind: GraphJob, Name: name}
	switch {
	case job.Matrix != nil:
		node.ID, node.Kind, node.Name = job.Matrix.GroupID, GraphMatrix, job.Matrix.BaseName
	case job.arrayGroup != "":
		node.ID, node.Kind = job.arrayGroup, GraphArray
	}
	if node.Name == "" {
		node.Name = node.ID
	}
	return node
}
