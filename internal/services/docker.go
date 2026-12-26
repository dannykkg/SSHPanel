package services

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
)

type DockerPortMapping struct {
	HostIP        string `json:"hostIp"`
	HostPort      int    `json:"hostPort"`
	ContainerPort string `json:"containerPort"`
	Protocol      string `json:"protocol"`
}

type DockerContainer struct {
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	Image          string              `json:"image"`
	State          string              `json:"state"` // running | exited | paused | restarting | created | dead
	Status         string              `json:"status"`
	Ports          string              `json:"ports"`
	PortMappings   []DockerPortMapping `json:"portMappings"`
	ComposeProject string              `json:"composeProject,omitempty"`
	ComposeService string              `json:"composeService,omitempty"`
	// Compose labels: let v1 stacks (no `compose ls`) get working dir and config file.
	ComposeWorkDir string `json:"composeWorkDir,omitempty"`
	ComposeConfig  string `json:"composeConfig,omitempty"`
	CreatedAt      string `json:"createdAt"`
	Networks       string `json:"networks"`
}

type DockerContainerStats struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	CPUPerc  string `json:"cpuPerc"`
	MemUsage string `json:"memUsage"`
	MemPerc  string `json:"memPerc"`
	NetIO    string `json:"netIo"`
	BlockIO  string `json:"blockIo"`
	PIDs     string `json:"pids"`
}

type DockerMount struct {
	Type        string `json:"type"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Mode        string `json:"mode"`
	RW          bool   `json:"rw"`
}

type DockerEnvVar struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Sensitive bool   `json:"sensitive"`
}

type DockerInspectInfo struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Image         string         `json:"image"`
	State         string         `json:"state"`
	RestartPolicy string         `json:"restartPolicy"`
	Command       string         `json:"command"`
	Created       string         `json:"created"`
	IPAddress     string         `json:"ipAddress"`
	Networks      []string       `json:"networks"`
	Ports         []string       `json:"ports"`
	Mounts        []DockerMount  `json:"mounts"`
	Env           []DockerEnvVar `json:"env"`
}

type DockerImage struct {
	ID           string `json:"id"`
	Repository   string `json:"repository"`
	Tag          string `json:"tag"`
	Size         string `json:"size"`
	CreatedSince string `json:"createdSince"`
	InUse        bool   `json:"inUse"`
}

type DockerDiskUsage struct {
	ImagesSize     string `json:"imagesSize"`
	ContainersSize string `json:"containersSize"`
	VolumesSize    string `json:"volumesSize"`
	BuildCacheSize string `json:"buildCacheSize"`
}

func isDockerPermErr(out string, err error) bool {
	s := strings.ToLower(out)
	if err != nil {
		s += " " + strings.ToLower(err.Error())
	}
	return strings.Contains(s, "permission denied") && (strings.Contains(s, "docker") || strings.Contains(s, "connect"))
}

func isDockerMissing(out string) bool {
	s := strings.ToLower(out)
	return strings.Contains(s, "command not found") ||
		strings.Contains(s, "no such file or directory") ||
		strings.Contains(s, "not recognized as the name of a cmdlet") ||
		strings.Contains(s, "commandnotfoundexception")
}

// runDockerCmd executes a docker CLI command, transparently retrying with ExecSudo if docker.sock requires root.
func runDockerCmd(ctx context.Context, pool *sshpool.Pool, hostID, cmd string) (string, bool, error) {
	out, err := pool.Exec(ctx, hostID, "", cmd+" 2>&1")
	if err == nil {
		return out, false, nil
	}
	if isDockerMissing(out) {
		return out, false, apperr.New("services.docker_not_installed", "Docker not found (docker is not installed on this host or not in PATH)")
	}
	if !pool.IsWindowsHost(hostID) && isDockerPermErr(out, err) {
		sout, serr := pool.ExecSudo(ctx, hostID, "", cmd+" 2>&1")
		return sout, true, serr
	}
	return out, false, fmt.Errorf("%s", firstNonEmpty(strings.TrimSpace(out), err.Error()))
}

// DockerNeedsSudo checks if docker commands on hostID need sudo.
func DockerNeedsSudo(ctx context.Context, pool *sshpool.Pool, hostID string) (bool, error) {
	out, err := pool.Exec(ctx, hostID, "", "docker info --format '{{.ServerVersion}}' 2>&1")
	if err == nil {
		return false, nil
	}
	if isDockerMissing(out) {
		return false, apperr.New("services.docker_not_installed", "Docker not found (docker is not installed on this host or not in PATH)")
	}
	if isDockerPermErr(out, err) {
		return true, nil
	}
	return false, fmt.Errorf("%s", firstNonEmpty(strings.TrimSpace(out), err.Error()))
}

type rawDockerPS struct {
	ID        string `json:"ID"`
	Names     string `json:"Names"`
	Image     string `json:"Image"`
	State     string `json:"State"`
	Status    string `json:"Status"`
	Ports     string `json:"Ports"`
	Labels    string `json:"Labels"`
	CreatedAt string `json:"CreatedAt"`
	Networks  string `json:"Networks"`
}

func ListDockerContainers(ctx context.Context, pool *sshpool.Pool, hostID string) ([]DockerContainer, error) {
	out, _, err := runDockerCmd(ctx, pool, hostID, `docker ps -a --no-trunc=false --format '{{json .}}'`)
	if err != nil {
		return nil, err
	}
	return parseDockerPSOutput(out), nil
}

func parseDockerPSOutput(out string) []DockerContainer {
	res := []DockerContainer{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var r rawDockerPS
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			continue
		}
		labels := parseDockerLabels(r.Labels)
		state := strings.ToLower(strings.TrimSpace(r.State))
		if state == "" {
			if strings.HasPrefix(strings.ToLower(r.Status), "up") {
				state = "running"
			} else {
				state = "exited"
			}
		}
		res = append(res, DockerContainer{
			ID:             r.ID,
			Name:           strings.TrimPrefix(strings.TrimSpace(r.Names), "/"),
			Image:          r.Image,
			State:          state,
			Status:         r.Status,
			Ports:          r.Ports,
			PortMappings:   parseDockerPorts(r.Ports),
			ComposeProject: labels["com.docker.compose.project"],
			ComposeService: labels["com.docker.compose.service"],
			ComposeWorkDir: labels["com.docker.compose.project.working_dir"],
			ComposeConfig:  strings.TrimSpace(strings.Split(labels["com.docker.compose.project.config_files"], ",")[0]),
			CreatedAt:      r.CreatedAt,
			Networks:       r.Networks,
		})
	}
	return res
}

func parseDockerLabels(raw string) map[string]string {
	m := map[string]string{}
	for _, part := range strings.Split(raw, ",") {
		if eq := strings.IndexByte(part, '='); eq > 0 {
			m[strings.TrimSpace(part[:eq])] = strings.TrimSpace(part[eq+1:])
		}
	}
	return m
}

var reDockerPortMap = regexp.MustCompile(`^([0-9a-fA-F:\.\[\]]+):(\d+)->(\d+)/(tcp|udp)$`)

func parseDockerPorts(raw string) []DockerPortMapping {
	out := []DockerPortMapping{}
	seen := map[string]bool{}
	for _, seg := range strings.Split(raw, ",") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		m := reDockerPortMap.FindStringSubmatch(seg)
		if len(m) != 5 {
			continue
		}
		hp, _ := strconv.Atoi(m[2])
		if hp <= 0 {
			continue
		}
		hostIP := strings.Trim(m[1], "[]")
		if hostIP == "0.0.0.0" || hostIP == "::" || hostIP == "" {
			hostIP = "127.0.0.1"
		}
		key := fmt.Sprintf("%d->%s/%s", hp, m[3], m[4])
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, DockerPortMapping{
			HostIP:        hostIP,
			HostPort:      hp,
			ContainerPort: m[3],
			Protocol:      m[4],
		})
	}
	return out
}

func CollectDockerStats(ctx context.Context, pool *sshpool.Pool, hostID string) ([]DockerContainerStats, error) {
	out, _, err := runDockerCmd(ctx, pool, hostID, `docker stats --no-stream --format '{{json .}}'`)
	if err != nil {
		return nil, err
	}
	res := []DockerContainerStats{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var item struct {
			ID       string `json:"ID"`
			Name     string `json:"Name"`
			CPUPerc  string `json:"CPUPerc"`
			MemUsage string `json:"MemUsage"`
			MemPerc  string `json:"MemPerc"`
			NetIO    string `json:"NetIO"`
			BlockIO  string `json:"BlockIO"`
			PIDs     string `json:"PIDs"`
		}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			continue
		}
		res = append(res, DockerContainerStats{
			ID:       item.ID,
			Name:     strings.TrimPrefix(item.Name, "/"),
			CPUPerc:  item.CPUPerc,
			MemUsage: item.MemUsage,
			MemPerc:  item.MemPerc,
			NetIO:    item.NetIO,
			BlockIO:  item.BlockIO,
			PIDs:     item.PIDs,
		})
	}
	return res, nil
}

func ControlDockerContainer(ctx context.Context, pool *sshpool.Pool, hostID, containerID, action string) (string, error) {
	cid := strings.TrimSpace(containerID)
	if cid == "" {
		return "", apperr.New("services.container_id_required", "container ID is required")
	}
	var cmd string
	switch action {
	case "start":
		cmd = "docker start " + sshpool.ShellQuote(cid)
	case "stop":
		cmd = "docker stop " + sshpool.ShellQuote(cid)
	case "restart":
		cmd = "docker restart " + sshpool.ShellQuote(cid)
	case "pause":
		cmd = "docker pause " + sshpool.ShellQuote(cid)
	case "unpause":
		cmd = "docker unpause " + sshpool.ShellQuote(cid)
	case "rm":
		cmd = "docker rm " + sshpool.ShellQuote(cid)
	case "rm-force":
		cmd = "docker rm -f " + sshpool.ShellQuote(cid)
	default:
		return "", apperr.New("services.unsupported_container_action", "unsupported container action: {action}", "action", action)
	}
	out, _, err := runDockerCmd(ctx, pool, hostID, cmd)
	return strings.TrimSpace(out), err
}

func TailDockerLogs(ctx context.Context, pool *sshpool.Pool, hostID, containerID string, tail int) (string, error) {
	if tail <= 0 || tail > 5000 {
		tail = 300
	}
	cmd := fmt.Sprintf("docker logs --tail %d %s", tail, sshpool.ShellQuote(containerID))
	out, _, err := runDockerCmd(ctx, pool, hostID, cmd)
	return out, err
}

func DockerLogStreamCmd(containerID string, tail int) string {
	if tail <= 0 || tail > 5000 {
		tail = 200
	}
	return fmt.Sprintf("docker logs -f --tail %d %s 2>&1", tail, sshpool.ShellQuote(containerID))
}

func DockerExecCmd(containerID, shell string, needsSudo bool) string {
	prefix := ""
	if needsSudo {
		prefix = "sudo "
	}
	q := sshpool.ShellQuote(containerID)
	if shell == "sh" || shell == "/bin/sh" {
		return fmt.Sprintf("%sdocker exec -it %s /bin/sh", prefix, q)
	}
	// Prefer bash when available inside the container, fallback to sh
	return fmt.Sprintf(`%sdocker exec -it %s sh -c 'if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi'`, prefix, q)
}

func InspectDockerContainer(ctx context.Context, pool *sshpool.Pool, hostID, containerID string) (DockerInspectInfo, error) {
	cmd := "docker inspect " + sshpool.ShellQuote(containerID)
	out, _, err := runDockerCmd(ctx, pool, hostID, cmd)
	if err != nil {
		return DockerInspectInfo{}, err
	}
	var arr []struct {
		ID      string `json:"Id"`
		Name    string `json:"Name"`
		Created string `json:"Created"`
		State   struct {
			Status string `json:"Status"`
		} `json:"State"`
		Config struct {
			Image string   `json:"Image"`
			Cmd   []string `json:"Cmd"`
			Env   []string `json:"Env"`
		} `json:"Config"`
		HostConfig struct {
			RestartPolicy struct {
				Name string `json:"Name"`
			} `json:"RestartPolicy"`
		} `json:"HostConfig"`
		Mounts []struct {
			Type        string `json:"Type"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
			Mode        string `json:"Mode"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
		NetworkSettings struct {
			IPAddress string `json:"IPAddress"`
			Ports     map[string][]struct {
				HostIP   string `json:"HostIp"`
				HostPort string `json:"HostPort"`
			} `json:"Ports"`
			Networks map[string]struct {
				IPAddress string `json:"IPAddress"`
			} `json:"Networks"`
		} `json:"NetworkSettings"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &arr); err != nil || len(arr) == 0 {
		return DockerInspectInfo{}, apperr.New("services.docker_inspect_parse_failed", "failed to parse docker inspect output")
	}
	raw := arr[0]
	shortID := raw.ID
	if len(shortID) > 12 {
		shortID = shortID[:12]
	}
	info := DockerInspectInfo{
		ID:            shortID,
		Name:          strings.TrimPrefix(raw.Name, "/"),
		Image:         raw.Config.Image,
		State:         raw.State.Status,
		RestartPolicy: raw.HostConfig.RestartPolicy.Name,
		Command:       strings.Join(raw.Config.Cmd, " "),
		Created:       raw.Created,
		IPAddress:     raw.NetworkSettings.IPAddress,
		Networks:      []string{},
		Ports:         []string{},
		Mounts:        []DockerMount{},
		Env:           []DockerEnvVar{},
	}
	for netName, nw := range raw.NetworkSettings.Networks {
		label := netName
		if nw.IPAddress != "" {
			label += " (" + nw.IPAddress + ")"
			if info.IPAddress == "" {
				info.IPAddress = nw.IPAddress
			}
		}
		info.Networks = append(info.Networks, label)
	}
	for cPort, binds := range raw.NetworkSettings.Ports {
		if len(binds) == 0 {
			info.Ports = append(info.Ports, cPort)
			continue
		}
		for _, b := range binds {
			info.Ports = append(info.Ports, fmt.Sprintf("%s:%s -> %s", firstNonEmpty(b.HostIP, "0.0.0.0"), b.HostPort, cPort))
		}
	}
	for _, m := range raw.Mounts {
		info.Mounts = append(info.Mounts, DockerMount{
			Type:        m.Type,
			Source:      m.Source,
			Destination: m.Destination,
			Mode:        m.Mode,
			RW:          m.RW,
		})
	}
	for _, e := range raw.Config.Env {
		k, v, _ := strings.Cut(e, "=")
		info.Env = append(info.Env, DockerEnvVar{
			Key:       k,
			Value:     v,
			Sensitive: isSensitiveEnvKey(k),
		})
	}
	return info, nil
}

func isSensitiveEnvKey(k string) bool {
	u := strings.ToUpper(k)
	for _, kw := range []string{"PASS", "SECRET", "TOKEN", "KEY", "CREDENTIAL", "AUTH", "PRIVATE", "DSN"} {
		if strings.Contains(u, kw) {
			return true
		}
	}
	return false
}

func ListDockerImages(ctx context.Context, pool *sshpool.Pool, hostID string) ([]DockerImage, error) {
	out, _, err := runDockerCmd(ctx, pool, hostID, `docker images --format '{{json .}}'`)
	if err != nil {
		return nil, err
	}
	usedSet := map[string]bool{}
	if psOut, _, psErr := runDockerCmd(ctx, pool, hostID, `docker ps -a --format '{{.Image}}'`); psErr == nil {
		for _, l := range strings.Split(psOut, "\n") {
			if s := strings.TrimSpace(l); s != "" {
				usedSet[s] = true
			}
		}
	}
	res := []DockerImage{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "{") {
			continue
		}
		var r struct {
			ID           string `json:"ID"`
			Repository   string `json:"Repository"`
			Tag          string `json:"Tag"`
			Size         string `json:"Size"`
			CreatedSince string `json:"CreatedSince"`
		}
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			continue
		}
		full := r.Repository
		if r.Tag != "" && r.Tag != "<none>" {
			full += ":" + r.Tag
		}
		inUse := usedSet[full] || usedSet[r.Repository] || usedSet[r.ID]
		res = append(res, DockerImage{
			ID:           r.ID,
			Repository:   r.Repository,
			Tag:          r.Tag,
			Size:         r.Size,
			CreatedSince: r.CreatedSince,
			InUse:        inUse,
		})
	}
	return res, nil
}

func RemoveDockerImage(ctx context.Context, pool *sshpool.Pool, hostID, imageID string, force bool) (string, error) {
	flag := ""
	if force {
		flag = "-f "
	}
	out, _, err := runDockerCmd(ctx, pool, hostID, "docker rmi "+flag+sshpool.ShellQuote(imageID))
	return strings.TrimSpace(out), err
}

func DockerSystemDF(ctx context.Context, pool *sshpool.Pool, hostID string) (DockerDiskUsage, error) {
	out, _, err := runDockerCmd(ctx, pool, hostID, `docker system df --format '{{json .}}'`)
	if err != nil {
		return DockerDiskUsage{}, err
	}
	var df DockerDiskUsage
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var r struct {
			Type        string `json:"Type"`
			Size        string `json:"Size"`
			Reclaimable string `json:"Reclaimable"`
		}
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			continue
		}
		val := r.Size
		if r.Reclaimable != "" {
			val += " " + i18n.T("services.docker.reclaimable", "size", r.Reclaimable)
		}
		switch strings.ToLower(r.Type) {
		case "images":
			df.ImagesSize = val
		case "containers":
			df.ContainersSize = val
		case "local volumes":
			df.VolumesSize = val
		case "build cache":
			df.BuildCacheSize = val
		}
	}
	return df, nil
}

func PruneDocker(ctx context.Context, pool *sshpool.Pool, hostID, target string) (string, error) {
	var cmd string
	switch target {
	case "images":
		cmd = "docker image prune -f"
	case "containers":
		cmd = "docker container prune -f"
	case "builder":
		cmd = "docker builder prune -f"
	case "system":
		cmd = "docker system prune -f"
	default:
		return "", apperr.New("services.unsupported_prune_target", "unsupported prune target: {target}", "target", target)
	}
	out, _, err := runDockerCmd(ctx, pool, hostID, cmd)
	return strings.TrimSpace(out), err
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
