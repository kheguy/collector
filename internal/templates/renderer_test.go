package templates

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"

	models "github.com/kheguy/collector/internal/model"
	"github.com/stretchr/testify/require"
)

func TestTemplateRendererMetrics(t *testing.T) {
	t.Chdir("../..")
	renderer, err := MakeNewTemplateRenderer()
	require.NoError(t, err)
	data := struct {
		Title   string
		Metrics []models.MetricItem
	}{
		Title: "Metrics <script>",
		Metrics: []models.MetricItem{
			{Name: "Alloc", Value: "1048576"},
			{Name: "<script>metric</script>", Value: "<b>42</b>"},
		},
	}
	response := httptest.NewRecorder()

	renderer.Render(response, "list", data)

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "text/html; charset=utf-8", response.Header().Get("Content-Type"))
	body := response.Body.String()
	require.Contains(t, body, "<title>Metrics &lt;script&gt;</title>")
	require.Contains(t, body, "<span>Alloc</span>")
	require.Contains(t, body, "<span>1048576</span>")
	require.Contains(t, body, "<span>&lt;script&gt;metric&lt;/script&gt;</span>")
	require.Contains(t, body, "<span>&lt;b&gt;42&lt;/b&gt;</span>")
}

func TestTemplateRendererErrors(t *testing.T) {
	renderer := &TemplateRenderer{
		templates: map[string]*template.Template{
			"list": template.Must(template.New("layout").Parse("{{.Title}}")),
		},
	}
	response := httptest.NewRecorder()
	renderer.Render(response, "missing", nil)
	require.Equal(t, http.StatusNotFound, response.Code)
	require.Contains(t, response.Body.String(), "Template not found")

	response = httptest.NewRecorder()
	renderer.Render(response, "list", struct{}{})
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.Contains(t, response.Body.String(), "can't evaluate field Title")
}
