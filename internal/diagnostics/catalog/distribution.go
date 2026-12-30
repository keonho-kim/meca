// Purpose: Own distribution requirements, CLI option help and upgrade result messages.
// Pattern: Central diagnostic catalog.
// Usage: Startup and executable presentation share these messages.
// Related: internal/commands/startup/server.go, cmd/meca/help.go, cmd/meca/server_tui.go.
package catalog

const (
	DistributionUIFullRequired Message = "WebUI is unavailable in this server distribution"
	DistributionServerOnly     Message = "server distribution supports API serving; use meca [path] --server"
	MecaHelpAPI                Message = "meca [path] --server [--external-host] [--protocol sse|socket|grpc] [--listen IP:port]\n            [--session ID] [--concurrency N] [--token-file PATH] [--tls-cert PATH --tls-key PATH]\n            [--allow-host host:port] [--allow-origin http(s)://host:port]"
	DistributionServerRequired Message = "server is unavailable in this terminal build"
	conversationUsage                  = "meca [path] [--session ID] [--mode single|team|swarm] [-p|--print] [--image PATH] [--format text|json] [prompt]"
	MecaHelpCommon             Message = conversationUsage + "\n       meca [path] --session ID --export\n       meca [path] [--session ID] --diagnose [--format text|json]"
	MecaHelpServer             Message = "       meca [path] --desktop\n       meca [path] --server [--ui] [--external-host] [--protocol sse|socket|grpc] [--listen IP:port]\n            [--session ID] [--concurrency N] [--token-file PATH] [--tls-cert PATH --tls-key PATH]\n            [--allow-host host:port] [--allow-origin http(s)://host:port]"
	MecaHelpMaintenance        Message = "       meca install [--migrate-sessions] [--ext browser|desktop|macos-vm ...]\n       meca install --ext browser desktop\n       meca setup macos-vm (%s, Apple Silicon)\n       meca upgrade\n       meca uninstall\n       meca develop [--skill NAME] \"keywords\" (%s)"
)
