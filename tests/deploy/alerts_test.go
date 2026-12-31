package deploy_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// An alert on a metric that does not exist never fires and nobody notices.
func TestAlertRulesUseMetricsTheAPIServes(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(templateDir, "alerts.yml"))
	require.NoError(t, err)
	var rules struct {
		Groups []struct {
			Rules []struct {
				Alert       string            `yaml:"alert"`
				Expr        string            `yaml:"expr"`
				Labels      map[string]string `yaml:"labels"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"rules"`
		} `yaml:"groups"`
	}
	require.NoError(t, yaml.Unmarshal(content, &rules))
	source, err := os.ReadFile(filepath.Join("..", "..", "internal", "platform", "telemetry", "metrics.go"))
	require.NoError(t, err)

	served := map[string]bool{"up": true, "go_sql_in_use_connections": true, "go_sql_max_open_connections": true}
	for _, match := range regexp.MustCompile(`(?:Name:\s*|NewDesc\()"([a-z_]+)"`).FindAllStringSubmatch(string(source), -1) {
		served[match[1]] = true
	}
	selector := regexp.MustCompile(`([a-z_]+)\{`)
	names := make(map[string]bool)
	for _, group := range rules.Groups {
		for _, rule := range group.Rules {
			require.False(t, names[rule.Alert], rule.Alert)
			names[rule.Alert] = true
			require.Contains(t, []string{"critical", "warning"}, rule.Labels["severity"], rule.Alert)
			require.NotEmpty(t, rule.Annotations["summary"], rule.Alert)
			metrics := selector.FindAllStringSubmatch(rule.Expr, -1)
			require.NotEmpty(t, metrics, rule.Alert)
			for _, metric := range metrics {
				require.True(t, served[strings.TrimSuffix(metric[1], "_bucket")], "%s uses %s", rule.Alert, metric[1])
			}
			require.Equal(t, len(metrics), strings.Count(rule.Expr, `job="cms-api"`), "%s must select one job", rule.Alert)
		}
	}
	require.Len(t, names, 7)
}
