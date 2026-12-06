package productcreator

import "context"

type processingPublicationKey struct{}

func WithProcessingPublication(ctx context.Context) context.Context {
	return context.WithValue(ctx, processingPublicationKey{}, true)
}

func PublishForCustomerProcessing(ctx context.Context) bool {
	enabled, _ := ctx.Value(processingPublicationKey{}).(bool)
	return enabled
}
