package status

import (
	"testing"

	"github.com/clevyr/kubedb/internal/config/conftypes"
	"github.com/clevyr/kubedb/internal/kubernetes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func Test_canCreate(t *testing.T) {
	clientset := kubernetesfake.NewClientset()
	clientset.PrependReactor("create", "selfsubjectaccessreviews",
		func(action k8stesting.Action) (bool, runtime.Object, error) {
			review := action.(k8stesting.CreateAction).GetObject().(*authorizationv1.SelfSubjectAccessReview)
			attrs := review.Spec.ResourceAttributes
			review.Status.Allowed = attrs.Namespace == "default" && attrs.Verb == "create" &&
				attrs.Group == "batch" && attrs.Resource == "jobs"
			return true, review, nil
		},
	)
	conf := &conftypes.Global{Client: kubernetes.KubeClient{ClientSet: clientset, Namespace: "default"}}

	allowed, err := canCreate(t.Context(), conf, "batch", "jobs")
	require.NoError(t, err)
	assert.True(t, allowed)

	allowed, err = canCreate(t.Context(), conf, "", "secrets")
	require.NoError(t, err)
	assert.False(t, allowed)
}
