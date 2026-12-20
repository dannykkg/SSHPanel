package main

import (
	"context"
	"time"

	"sshpanel/internal/localmon"
	"sshpanel/internal/services"
)

// --- Crontab ---

func (a *App) ListCrontab(hostID, scope string) (services.CronTabDoc, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListCrontab(ctx, a.pool, hostID, scope)
}

func (a *App) PreviewCronNextRuns(expr string) ([]string, error) {
	return services.ComputeCronNextRuns(expr, 5)
}

func (a *App) SaveCrontab(hostID string, doc services.CronTabDoc, rawOverride string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.SaveCrontab(ctx, a.pool, hostID, doc, rawOverride)
}

func (a *App) RunCronJobNow(hostID, scope string, envLines []string, command string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	return services.RunCronJobNow(ctx, a.pool, hostID, scope, envLines, command)
}

// --- Firewall (UFW / Firewalld) ---

func (a *App) GetFirewallStatus(hostID string) (services.FirewallStatus, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 18*time.Second)
	defer cancel()
	return services.GetFirewallStatus(ctx, a.store, a.pool, hostID)
}

func (a *App) AddFirewallRule(hostID string, input services.FirewallRuleInput) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return services.AddFirewallRule(ctx, a.pool, hostID, input)
}

func (a *App) DeleteFirewallRule(hostID, backend, ruleID string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return services.DeleteFirewallRule(ctx, a.pool, hostID, backend, ruleID)
}

func (a *App) ToggleFirewall(hostID, backend string, enable bool) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.ToggleFirewall(ctx, a.store, a.pool, hostID, backend, enable)
}

// --- Supervisor ---

func (a *App) ListSupervisorProcs(hostID string) ([]services.SupervisorProc, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListSupervisorProcs(ctx, a.pool, hostID)
}

func (a *App) ControlSupervisorProc(hostID, name, action string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.ControlSupervisorProc(ctx, a.pool, hostID, name, action)
}

func (a *App) SupervisorRereadUpdate(hostID string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.SupervisorRereadUpdate(ctx, a.pool, hostID)
}

func (a *App) ListSupervisorConfs(hostID string) ([]services.SupervisorConfFile, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.ListSupervisorConfs(ctx, a.pool, hostID)
}

func (a *App) TailSupervisorLog(hostID, name string, stderr bool) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.TailSupervisorLog(ctx, a.pool, hostID, name, stderr)
}

func (a *App) StartSupervisorLogStream(hostID, name string, stderr bool) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()
	cmd, needsSudo, err := services.SupervisorLogStreamCmd(ctx, a.pool, hostID, name, stderr)
	if err != nil {
		return "", err
	}
	return a.startStreamInternal(hostID, cmd, needsSudo)
}

// --- Caddy ---

func (a *App) DetectCaddy(hostID string) (services.CaddyDoc, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return services.DetectCaddy(ctx, a.pool, hostID)
}

func (a *App) CompileCaddyPreview(blocks []services.CaddySiteBlock) string {
	return services.CompileCaddyBlocks(blocks)
}

func (a *App) ParseCaddySource(cfgPath, content string) services.CaddyDoc {
	return services.ParseCaddyfile(cfgPath, content)
}

func (a *App) ValidateCaddyfile(hostID, cfgPath, content string) (services.NginxSaveResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	ok, msg, err := services.ValidateCaddyfile(ctx, a.pool, hostID, cfgPath, content)
	return services.NginxSaveResult{OK: ok, Output: msg}, err
}

// --- Local Performance Monitor ---

func (a *App) GetLocalMonitorSnapshot(includeProcesses bool) (localmon.Snapshot, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return localmon.Snapshot{}, err
	}
	if a.localMon == nil {
		a.localMon = localmon.NewCollector()
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	return a.localMon.Collect(ctx, includeProcesses)
}

func (a *App) KillLocalProcess(pid int, force bool) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	a.vault.TouchActivity()
	return localmon.KillProcess(pid, force)
}

func (a *App) SaveAndReloadCaddy(hostID, cfgPath, content string, doReload bool) (services.NginxSaveResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return services.SaveAndReloadCaddy(ctx, a.pool, hostID, cfgPath, content, doReload)
}
