// Package deploy_test checks deploy/infra-stack (InfraStack `infra new … cms-api-go`) against the
// real configuration loader: after InfraStack replaces its tokens, the environment each compose
// service receives must load and validate, and only api-migrate may hold the database owner.
package deploy_test

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/korwlik23/go-api-starter/internal/platform/config"
)

var templateDir = filepath.Join("..", "..", "deploy", "infra-stack")

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Image       string            `yaml:"image"`
	EnvFile     any               `yaml:"env_file"`
	Environment map[string]string `yaml:"environment"`
	Profiles    []string          `yaml:"profiles"`
	ReadOnly    bool              `yaml:"read_only"`
	CapDrop     []string          `yaml:"cap_drop"`
	SecurityOpt []string          `yaml:"security_opt"`
	Labels      []string          `yaml:"labels"`
	Volumes     []string          `yaml:"volumes"`
	Healthcheck struct {
		Test []string `yaml:"test"`
	} `yaml:"healthcheck"`
}

func randomHex(t *testing.T) string {
	t.Helper()
	b := make([]byte, 24)
	_, err := rand.Read(b)
	require.NoError(t, err)
	return hex.EncodeToString(b)
}

func randomB64(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	_, err := rand.Read(b)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(b)
}

// projectEnv = .env.example after InfraStack's create-project (project "shop-api", suite "shop").
func projectEnv(t *testing.T) map[string]string {
	t.Helper()
	file, err := os.Open(filepath.Join(templateDir, ".env.example"))
	require.NoError(t, err)
	defer file.Close()

	fixed := map[string]string{
		"__PROJECT__":             "shop-api",
		"__DB_USER__":             "shop_api",
		"__DB_RUNTIME_USER__":     "shop_api_rt",
		"__SUITE_ORIGIN:api__":    "https://shop-api.example.com",
		"__SUITE_ORIGIN:admin__":  "https://shop-admin.example.com",
		"__SUITE_ORIGIN:site__":   "https://shop.example.com",
		"__SUITE_HOST:api__":      "shop-api.example.com",
		"__PROXY_CIDR__":          "172.20.0.0/16",
		"__CLOUDFLARE_CIDRS__":    "173.245.48.0/20,162.158.0.0/15,104.16.0.0/13,2606:4700::/32",
		"__ROOT:BASE_DOMAIN__":    "example.com",
		"__ROOT:REDIS_PASSWORD__": "redis-secret",
	}
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		require.True(t, ok, "invalid line %q", line)
		for token, replacement := range fixed {
			value = strings.ReplaceAll(value, token, replacement)
		}
		for strings.Contains(value, "__DB_PASSWORD__") || strings.Contains(value, "__DB_RUNTIME_PASSWORD__") ||
			strings.Contains(value, "__GENERATE__") {
			value = strings.Replace(value, "__DB_PASSWORD__", randomHex(t), 1)
			value = strings.Replace(value, "__DB_RUNTIME_PASSWORD__", randomHex(t), 1)
			value = strings.Replace(value, "__GENERATE__", randomHex(t), 1)
		}
		for strings.Contains(value, "__GENERATE_B64__") {
			value = strings.Replace(value, "__GENERATE_B64__", randomB64(t), 1)
		}
		require.NotRegexp(t, `__[A-Z_]+(:[a-z]+)?__`, value, "%s uses a token InfraStack does not know", key)
		values[key] = value
	}
	require.NoError(t, scanner.Err())
	return values
}

func loadCompose(t *testing.T) composeFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(templateDir, "docker-compose.yml"))
	require.NoError(t, err)
	var compose composeFile
	require.NoError(t, yaml.Unmarshal(raw, &compose))
	return compose
}

var interpolation = regexp.MustCompile(`\$\{([A-Z0-9_]+)(:?[-?][^}]*)?\}`)

// serviceEnv = what `docker compose` passes to the container (environment: only — no env_file).
func serviceEnv(t *testing.T, svc composeService, env map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for key, value := range svc.Environment {
		out[key] = interpolation.ReplaceAllStringFunc(value, func(match string) string {
			name := interpolation.FindStringSubmatch(match)[1]
			resolved, ok := env[name]
			require.True(t, ok, "%s references ${%s} which .env.example does not define", key, name)
			return resolved
		})
	}
	return out
}

func lookup(values map[string]string) config.LookupFunc {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestInfraStackServicesLoadAndValidate(t *testing.T) {
	env := projectEnv(t)
	compose := loadCompose(t)
	for _, name := range []string{"api", "api-migrate"} {
		svc, ok := compose.Services[name]
		require.True(t, ok, "service %s missing", name)
		values := serviceEnv(t, svc, env)
		cfg, err := config.Load(lookup(values))
		require.NoError(t, err, name)
		require.NoError(t, config.Validate(cfg), name)
	}
}

func TestInfraStackRedisIsOptInFromTheProjectEnv(t *testing.T) {
	env := projectEnv(t)
	compose := loadCompose(t)
	load := func() config.Config {
		cfg, err := config.Load(lookup(serviceEnv(t, compose.Services["api"], env)))
		require.NoError(t, err)
		require.NoError(t, config.Validate(cfg))
		return cfg
	}
	require.False(t, load().Redis.Enabled)

	env["REDIS_ENABLED"], env["REDIS_PASSWORD"] = "true", randomHex(t)
	env["CACHE_STORE"], env["RATE_LIMIT_STORE"], env["SESSION_STORE"] = "redis", "redis", "redis"
	cfg := load()
	require.True(t, cfg.Redis.Enabled)
	require.Equal(t, "redis", cfg.Cache.Store)
	require.Equal(t, "redis", cfg.RateLimits.Store)
	require.Equal(t, "redis", cfg.Session.Store)
}

func TestInfraStackKeepsMetricsOffThePublicRoute(t *testing.T) {
	env := projectEnv(t)
	api := loadCompose(t).Services["api"]
	require.Empty(t, serviceEnv(t, api, env)["METRICS_LISTEN"], "off by default")

	env["METRICS_LISTEN"] = "0.0.0.0:9090"
	cfg, err := config.Load(lookup(serviceEnv(t, api, env)))
	require.NoError(t, err)
	require.NoError(t, config.Validate(cfg))
	require.Contains(t, strings.Join(api.Labels, "\n"), "loadbalancer.server.port=8080")
	require.NotContains(t, strings.Join(api.Labels, "\n"), "9090")
	raw, err := os.ReadFile(filepath.Join(templateDir, "docker-compose.yml"))
	require.NoError(t, err)
	require.NotRegexp(t, `(?m)^\s+ports:`, string(raw), "no port may be published on the host")
}

func TestOnlyMigrateServiceHoldsDatabaseOwner(t *testing.T) {
	env := projectEnv(t)
	compose := loadCompose(t)
	api := serviceEnv(t, compose.Services["api"], env)
	migrate := serviceEnv(t, compose.Services["api-migrate"], env)

	require.Equal(t, env["DB_RUNTIME_USER"], api["DB_USER"])
	require.Equal(t, env["DB_RUNTIME_PASSWORD"], api["DB_PASSWORD"])
	require.Equal(t, env["DB_USERNAME"], migrate["DB_USER"])
	require.Equal(t, env["DB_PASSWORD"], migrate["DB_PASSWORD"])
	for key, value := range api {
		require.NotEqual(t, env["DB_PASSWORD"], value, "api receives the owner password via %s", key)
	}
	for _, name := range []string{"api", "api-migrate"} {
		require.Nil(t, compose.Services[name].EnvFile, "%s must not use env_file (it would leak the owner password)", name)
	}
	require.Contains(t, compose.Services["api-migrate"].Profiles, "tools", "api-migrate must not start with up")
	require.Equal(t, "api", env["ROLLOUT_SERVICE"])
	require.Equal(t, "api-migrate", env["DEPLOY_MIGRATE_SERVICE"])
}

func TestInfraStackKeysForBackupAndDBUser(t *testing.T) {
	env := projectEnv(t)
	// InfraStack backup / restore / db-user read these names (backup/scripts/project-db-lib.sh)
	require.Equal(t, "postgres", env["DB_HOST"])
	require.Equal(t, "shop-api_db", env["DB_DATABASE"])
	require.NotEmpty(t, env["DB_USERNAME"])
	require.NotEmpty(t, env["DB_RUNTIME_USER"])
	require.NotEqual(t, env["DB_USERNAME"], env["DB_RUNTIME_USER"])
}

func TestRollingDeployContract(t *testing.T) {
	compose := loadCompose(t)
	api := compose.Services["api"]
	health := strings.Join(api.Healthcheck.Test, " ")
	require.Contains(t, health, "/tmp/drain", "healthcheck must fail while draining")
	require.Contains(t, health, "/readyz")
	labels := strings.Join(api.Labels, "\n")
	require.Contains(t, labels, "docker-rollout.pre-stop-hook=touch /tmp/drain")
	require.Contains(t, labels, "traefik.http.routers.__PROJECT__.rule")
	require.NotContains(t, labels, "go-lang-api", "router names must be per project")
	for _, name := range []string{"api", "api-migrate"} {
		svc := compose.Services[name]
		require.Equal(t, "${APP_IMAGE}", svc.Image, name)
		require.True(t, svc.ReadOnly, name)
		require.Contains(t, svc.CapDrop, "ALL", name)
		require.Contains(t, svc.SecurityOpt, "no-new-privileges:true", name)
	}
	raw, err := os.ReadFile(filepath.Join(templateDir, "docker-compose.yml"))
	require.NoError(t, err)
	require.Contains(t, string(raw), "# build: ./src", "InfraStack enables local builds from this line")
}

func TestBootstrapRunsOnlyInMigrateService(t *testing.T) {
	env := projectEnv(t)
	compose := loadCompose(t)
	api := serviceEnv(t, compose.Services["api"], env)
	migrate := serviceEnv(t, compose.Services["api-migrate"], env)

	require.Equal(t, "/app/bootstrap", env["DEPLOY_SEED_CMD"], "first-deploy seed must be the idempotent bootstrap, not fixtures")
	require.GreaterOrEqual(t, len(migrate["BOOTSTRAP_PASSWORD"]), 12)
	require.LessOrEqual(t, len(migrate["BOOTSTRAP_PASSWORD"]), 128)
	require.Equal(t, "admin@example.com", migrate["BOOTSTRAP_EMAIL"])
	for _, key := range []string{"BOOTSTRAP_ACCOUNT_SLUG", "BOOTSTRAP_ACCOUNT_ROLE_NAME", "BOOTSTRAP_SYSTEM_ROLE_NAME"} {
		require.NotEmpty(t, migrate[key], key)
	}
	for key := range api {
		require.False(t, strings.HasPrefix(key, "BOOTSTRAP_"), "api must not receive %s", key)
	}
}

func TestWritableDataLivesOnVolume(t *testing.T) {
	env := projectEnv(t)
	compose := loadCompose(t)
	api := serviceEnv(t, compose.Services["api"], env)
	require.Contains(t, compose.Services["api"].Volumes, "data:/app/var", "read_only rootfs: media/mail need a volume")
	require.True(t, strings.HasPrefix(api["MEDIA_STORAGE_ROOT"], "/app/var/"))
	require.True(t, strings.HasPrefix(api["MAIL_LOCAL_ROOT"], "/app/var/"))
	require.Equal(t, "production", api["APP_ENV"])
	require.Equal(t, "true", api["SESSION_COOKIE_SECURE"])
	require.Equal(t, "0.0.0.0:8080", api["HTTP_ADDRESS"])
}

// auto-deploy (git, path ใน repo) และ deploy-db (hash ใน image, WORKDIR /app) จับว่าต้อง seed ใหม่จาก path นี้ —
// ไม่ใช้ /app/bootstrap เพราะ binary เปลี่ยนทุก commit → bootstrap รันซ้ำทุก deploy และล้มถ้าผู้ดูแลเปลี่ยนอีเมล
func TestSeedMarkerIsStableAndInImage(t *testing.T) {
	env := projectEnv(t)
	require.Equal(t, "deploy/infra-stack/bootstrap.version", env["DEPLOY_SEED_PATHS"])
	_, err := os.Stat(filepath.Join("..", "..", env["DEPLOY_SEED_PATHS"]))
	require.NoError(t, err, "seed marker must exist in the repo")
	dockerfile, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	require.NoError(t, err)
	require.Contains(t, string(dockerfile), "deploy/infra-stack/bootstrap.version /app/deploy/infra-stack/bootstrap.version")
	require.Equal(t, "/readyz", env["HEALTHCHECK_PATH"], "infra smoke checks this path")
}

// เว็บในเครื่องเดียวกัน (suite) เรียก API ผ่าน network ภายใน http://<project>:8080 — ต้องมี alias ที่ไม่ชนกันข้าม suite
func TestAPIReachableOnInternalNetworkByProjectName(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(templateDir, "docker-compose.yml"))
	require.NoError(t, err)
	var compose struct {
		Services map[string]yaml.Node `yaml:"services"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &compose))
	apiNode := compose.Services["api"]
	var api struct {
		Networks map[string]struct {
			Aliases []string `yaml:"aliases"`
		} `yaml:"networks"`
	}
	require.NoError(t, apiNode.Decode(&api), "api networks must use the map form (aliases)")
	proxy, ok := api.Networks["proxy"]
	require.True(t, ok, "api must join the proxy network")
	require.Contains(t, proxy.Aliases, "__PROJECT__")
	_, ok = api.Networks["backend"]
	require.True(t, ok, "api must keep the backend network (Postgres)")
}

// rate limit ต้องนับที่ผู้ใช้จริง: เชื่อ Traefik / เว็บ SSR (network proxy) และ Cloudflare edge
func TestTrustedProxiesCoverTraefikAndCloudflare(t *testing.T) {
	env := projectEnv(t)
	api := serviceEnv(t, loadCompose(t).Services["api"], env)
	trusted, err := config.ParseTrustedProxyCIDRs(strings.Split(api["TRUSTED_PROXY_CIDRS"], ","))
	require.NoError(t, err)
	for _, address := range []string{"172.20.0.5", "162.158.1.1", "104.16.0.1", "2606:4700::1"} {
		require.True(t, trusted.Contains(netip.MustParseAddr(address)), "%s must be trusted", address)
	}
	require.False(t, trusted.Contains(netip.MustParseAddr("203.0.113.7")), "visitors must not be trusted")
}

// The Cloudflare list lives in infra-stack's Traefik config; a copy here would drift when Cloudflare changes it.
func TestTrustedProxiesTakeCloudflareListFromInfraStack(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(templateDir, ".env.example"))
	require.NoError(t, err)
	require.Contains(t, string(raw), "\nTRUSTED_PROXY_CIDRS=__PROXY_CIDR__,__CLOUDFLARE_CIDRS__\n")
}

// /docs เปิดเอกสาร public เสมอ ส่วนเอกสาร admin/site-server ต้องเปิดเองด้วย API_DOCS_ADMIN
func TestAdminAPIDocsAreOffByDefault(t *testing.T) {
	env := projectEnv(t)
	api := serviceEnv(t, loadCompose(t).Services["api"], env)
	value, ok := api["API_DOCS_ADMIN"]
	require.True(t, ok, "compose must pass API_DOCS_ADMIN to the api service")
	require.Equal(t, "false", value)
}
