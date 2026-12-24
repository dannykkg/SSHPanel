package main

import (
	"context"
	"strings"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/services"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

// --- Docker Containers & Images ---

func (a *App) ListDockerContainers(hostID string) ([]services.DockerContainer, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListDockerContainers(ctx, a.pool, hostID)
}

func (a *App) CollectDockerStats(hostID string) ([]services.DockerContainerStats, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 18*time.Second)
	defer cancel()
	return services.CollectDockerStats(ctx, a.pool, hostID)
}

func (a *App) ControlDockerContainer(hostID, containerID, action string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 35*time.Second)
	defer cancel()
	return services.ControlDockerContainer(ctx, a.pool, hostID, containerID, action)
}

func (a *App) InspectDockerContainer(hostID, containerID string) (services.DockerInspectInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.InspectDockerContainer(ctx, a.pool, hostID, containerID)
}

func (a *App) TailDockerLogs(hostID, containerID string, tail int) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.TailDockerLogs(ctx, a.pool, hostID, containerID, tail)
}

func (a *App) StartDockerLogStream(hostID, containerID string, tail int) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	needsSudo, err := services.DockerNeedsSudo(ctx, a.pool, hostID)
	if err != nil {
		return "", err
	}
	return a.startStreamInternal(hostID, services.DockerLogStreamCmd(containerID, tail), needsSudo)
}

func (a *App) GetDockerExecCmd(hostID, containerID, shell string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	needsSudo, err := services.DockerNeedsSudo(ctx, a.pool, hostID)
	if err != nil {
		return "", err
	}
	return services.DockerExecCmd(containerID, shell, needsSudo), nil
}

func (a *App) ListDockerImages(hostID string) ([]services.DockerImage, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListDockerImages(ctx, a.pool, hostID)
}

func (a *App) StartDockerPullStream(hostID, imageRef string) (string, error) {
	ref := strings.TrimSpace(imageRef)
	if ref == "" {
		return "", apperr.New("app.image_name_required", "image name cannot be empty")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	needsSudo, err := services.DockerNeedsSudo(ctx, a.pool, hostID)
	if err != nil {
		return "", err
	}
	return a.startStreamInternal(hostID, "docker pull "+sshpool.ShellQuote(ref)+" 2>&1", needsSudo)
}

func (a *App) RemoveDockerImage(hostID, imageID string, force bool) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.RemoveDockerImage(ctx, a.pool, hostID, imageID, force)
}

func (a *App) DockerSystemDF(hostID string) (services.DockerDiskUsage, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.DockerSystemDF(ctx, a.pool, hostID)
}

func (a *App) PruneDocker(hostID, target string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
	defer cancel()
	return services.PruneDocker(ctx, a.pool, hostID, target)
}

// --- Docker Compose ---

func (a *App) ListComposeProjects(hostID string) ([]services.ComposeProject, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return services.ListComposeProjects(ctx, a.store, a.pool, hostID)
}

func (a *App) SaveComposeProjectMeta(meta store.ComposeProjectMeta) (store.ComposeProjectMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.ComposeProjectMeta{}, err
	}
	return a.store.SaveComposeProject(meta)
}

func (a *App) DeleteComposeProjectMeta(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	return a.store.DeleteComposeProject(id)
}

func (a *App) ValidateComposeFile(hostID, workDir, content string) (services.NginxSaveResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	ok, msg, err := services.ValidateComposeFile(ctx, a.pool, hostID, workDir, content)
	return services.NginxSaveResult{OK: ok, Output: msg}, err
}

func (a *App) ReadComposeFile(hostID, filePath string) (services.ComposeFileReadResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ReadComposeFile(ctx, a.pool, hostID, filePath)
}

func (a *App) SaveComposeFile(hostID, workDir, filePath, content string, isEnv bool) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.SaveComposeFile(ctx, a.pool, hostID, workDir, filePath, content, isEnv)
}

func (a *App) RunComposeAction(hostID, workDir, configFile, action string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 120*time.Second)
	defer cancel()
	return services.RunComposeAction(ctx, a.pool, hostID, workDir, configFile, action)
}

func (a *App) StartComposeLogStream(hostID, workDir, configFile, service string, tail int) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	cmd, needsSudo, err := services.ComposeLogStreamCmd(ctx, a.pool, hostID, workDir, configFile, service, tail)
	if err != nil {
		return "", err
	}
	return a.startStreamInternal(hostID, cmd, needsSudo)
}
