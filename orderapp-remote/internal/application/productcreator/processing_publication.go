package productcreator

import "context"

type processingPublicationKey struct{}

type processingPublication struct {
	all   bool
	nodes []string
}

func WithProcessingPublication(ctx context.Context) context.Context {
	return context.WithValue(ctx, processingPublicationKey{}, processingPublication{all: true})
}

func WithSelectedProcessingPublication(ctx context.Context, nodes []string) context.Context {
	return context.WithValue(ctx, processingPublicationKey{}, processingPublication{nodes: nodes})
}

func PublishForCustomerProcessing(ctx context.Context) bool {
	publication, _ := ctx.Value(processingPublicationKey{}).(processingPublication)
	return publication.all || len(publication.nodes) > 0
}

func SelectedProcessingPublicationNodes(ctx context.Context) []string {
	publication, _ := ctx.Value(processingPublicationKey{}).(processingPublication)
	return publication.nodes
}

func ProcessingPublicationNodes(run Run) []string {
	values := ResolveWorkflowInputDefaults(run.Workflow, run.Inputs)
	var selected []string
	for _, node := range run.Workflow.Nodes {
		if node.Kind != ModuleProduct || (node.Config["data_role"] != "output" && workflowVersion(run.Workflow) != 1) {
			continue
		}
		row := values[node.ID]
		if row["enable_processing"] == true && row["action"] != "reuse" {
			selected = append(selected, node.ID)
		}
	}
	return selected
}
