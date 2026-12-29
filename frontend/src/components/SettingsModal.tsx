import React, { useEffect, useState } from 'react';
import { api } from '../api/backend';
import type { AppInfo, BiometricStatus, Settings, ToastLevel, UpdateCheckResult, VaultAutoBackup } from '../types';
import { Icon } from './Icons';
import { ModalShell } from './Modals';
import { applyTheme, normalizeTheme, type ThemePref } from '../utils/theme';
import { localeTag, useI18n, type LangPref } from '../i18n';
import { applyLanguage } from '../i18n/apply';
import { errorText } from '../i18n/errors';
import { IS_MAC } from '../utils/platform';

const AUTO_LOCK_OPTIONS = [5, 10, 15, 30, 60, 240, 0];
const PATROL_OPTIONS = [1, 5, 15, 30, 0];
const FONT_SIZES = [11, 12, 13, 14, 15, 16, 18, 20];
const SCROLLBACK = [1000, 5000, 10000, 50000, 100000];

type Section = 'general' | 'security' | 'terminal' | 'about';

export const SettingsModal: React.FC<{
  settings: Settings;
  onClose: () => void;
  onSave: (next: Settings) => Promise<void>;
  onToast: (msg: string, level?: ToastLevel) => void;
}> = ({ settings, onClose, onSave, onToast }) => {
  const { t } = useI18n();
  const initialTheme = normalizeTheme(settings.theme);
  const initialLang: LangPref = settings.language || '';
  const [section, setSection] = useState<Section>('general');
  const [theme, setTheme] = useState<ThemePref>(initialTheme);
  const [language, setLanguage] = useState<LangPref>(initialLang);
  const [autoLock, setAutoLock] = useState(
    AUTO_LOCK_OPTIONS.includes(settings.autoLockMinutes) ? settings.autoLockMinutes : 15,
  );
  const [patrol, setPatrol] = useState(
    PATROL_OPTIONS.includes(settings.patrolMinutes ?? 5) ? settings.patrolMinutes ?? 5 : 5,
  );
  const [fontSize, setFontSize] = useState(settings.terminalFontSize || 13);
  const [scrollback, setScrollback] = useState(settings.terminalScrollback || 5000);
  const [closeToTray, setCloseToTray] = useState(!!settings.closeToTray);
  const [saving, setSaving] = useState(false);
  const [err, setErr] = useState('');

  // Preview theme and language immediately; cancelling restores the saved ones.
  const pickTheme = (th: ThemePref) => {
    setTheme(th);
    applyTheme(th);
  };
  const pickLanguage = (l: LangPref) => {
    setLanguage(l);
    applyLanguage(l);
  };
  const cancel = () => {
    applyTheme(initialTheme);
    applyLanguage(initialLang);
    onClose();
  };

  const save = async () => {
    setSaving(true);
    setErr('');
    try {
      await onSave({
        ...settings,
        theme,
        language,
        autoLockMinutes: autoLock,
        patrolMinutes: patrol,
        terminalFontSize: fontSize,
        terminalScrollback: scrollback,
        closeToTray,
      });
    } catch (e: any) {
      setErr(errorText(e, t('common.saveFailed')));
      setSaving(false);
    }
  };

  const sections: [Section, string, string][] = [
    ['general', 'cog', t('settings.nav.general')],
    ['security', 'shield', t('settings.nav.security')],
    ['terminal', 'terminal', t('settings.nav.terminal')],
    ['about', 'info', t('settings.nav.about')],
  ];

  return (
    <ModalShell
      title={t('modals.settings.title')}
      sub={t('modals.settings.sub')}
      wide
      onClose={cancel}
      footer={
        <>
          <button type="button" onClick={cancel} className="btn btn-ghost">
            {t('common.cancel')}
          </button>
          <button type="button" onClick={save} disabled={saving} className="btn btn-primary">
            {saving ? t('common.saving') : t('common.save')}
          </button>
        </>
      }
    >
      <div className="seg w-full">
        {sections.map(([k, ic, label]) => (
          <button key={k} type="button" className={section === k ? 'on' : ''} onClick={() => setSection(k)}>
            <Icon name={ic} className="w-3.5 h-3.5" />
            <span>{label}</span>
          </button>
        ))}
      </div>

      {section === 'general' && (
        <GeneralSection
          theme={theme}
          language={language}
          patrol={patrol}
          closeToTray={closeToTray}
          onTheme={pickTheme}
          onLanguage={pickLanguage}
          onPatrol={setPatrol}
          onCloseToTray={setCloseToTray}
        />
      )}
      {section === 'security' && <SecuritySection autoLock={autoLock} onAutoLock={setAutoLock} onToast={onToast} />}
      {section === 'terminal' && (
        <div>
          <label className="label" htmlFor="settings-font">
            {t('settings.term.fontSize')}
          </label>
          <select id="settings-font" className="field" value={fontSize} onChange={(e) => setFontSize(Number(e.target.value))}>
            {FONT_SIZES.map((n) => (
              <option key={n} value={n}>
                {n}px
              </option>
            ))}
          </select>
          <div
            className="mt-3 rounded-xl p-3 mono"
            style={{ background: '#0b0d12', color: '#cfd6e4', fontSize, lineHeight: 1.45 }}
          >
            root@web-01:~# uptime
            <br />
            14:02:11 up 32 days, load average: 0.12, 0.08, 0.05
          </div>
          <div className="mt-1.5 text-[12px] text-[var(--mut)]">{t('settings.term.fontHint')}</div>
          <label className="label mt-4" htmlFor="settings-scrollback">
            {t('settings.term.scrollback')}
          </label>
          <select id="settings-scrollback" className="field" value={scrollback} onChange={(e) => setScrollback(Number(e.target.value))}>
            {SCROLLBACK.map((n) => (
              <option key={n} value={n}>
                {n.toLocaleString()}
              </option>
            ))}
          </select>
          <div className="mt-1.5 text-[12px] text-[var(--mut)]">{t('settings.term.scrollbackHint')}</div>
        </div>
      )}
      {section === 'about' && <AboutSection onToast={onToast} />}

      {err && <div className="bn-err rounded-[10px] px-3 py-2 text-[12.5px]">{err}</div>}
    </ModalShell>
  );
};

const GeneralSection: React.FC<{
  theme: ThemePref;
  language: LangPref;
  patrol: number;
  closeToTray: boolean;
  onTheme: (t: ThemePref) => void;
  onLanguage: (l: LangPref) => void;
  onPatrol: (n: number) => void;
  onCloseToTray: (v: boolean) => void;
}> = ({ theme, language, patrol, closeToTray, onTheme, onLanguage, onPatrol, onCloseToTray }) => {
  const { t } = useI18n();
  const themes: [ThemePref, string, string, string][] = [
    ['system', 'laptop', t('modals.settings.themeSystem'), t('modals.settings.themeSystemDesc')],
    ['light', 'sun', t('modals.settings.themeLight'), t('modals.settings.themeLightDesc')],
    ['dark', 'moon', t('modals.settings.themeDark'), t('modals.settings.themeDarkDesc')],
  ];
  const languages: [LangPref, string][] = [
    ['', t('common.langSystem')],
    ['zh-CN', t('common.langZh')],
    ['en', t('common.langEn')],
  ];
  return (
    <>
      <div>
        <label className="label">{t('modals.settings.appearance')}</label>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
          {themes.map(([k, ic, name, desc]) => (
            <button
              key={k}
              type="button"
              onClick={() => onTheme(k)}
              className={`opt ${theme === k ? 'on' : ''}`}
              aria-pressed={theme === k}
            >
              <div className="flex items-center gap-2 text-[13.5px] font-semibold">
                <Icon name={ic} className="w-3.5 h-3.5" />
                {name}
              </div>
              <div className="mt-1 text-[12px] text-[var(--mut)] leading-snug">{desc}</div>
            </button>
          ))}
        </div>
      </div>

      <div>
        <label className="label" htmlFor="settings-language">
          {t('common.language')}
        </label>
        <select id="settings-language" className="field" value={language} onChange={(e) => onLanguage(e.target.value as LangPref)}>
          {languages.map(([k, name]) => (
            <option key={k || 'system'} value={k}>
              {name}
            </option>
          ))}
        </select>
      </div>

      <div>
        <label className="label" htmlFor="settings-patrol">
          {t('settings.patrol')}
        </label>
        <select id="settings-patrol" className="field" value={patrol} onChange={(e) => onPatrol(Number(e.target.value))}>
          {PATROL_OPTIONS.map((m) => (
            <option key={m} value={m}>
              {m === 0 ? t('settings.patrolOff') : t('settings.patrolEvery', { m })}
            </option>
          ))}
        </select>
        <div className="mt-1.5 text-[12px] text-[var(--mut)]">{t('settings.patrolHint')}</div>
      </div>

      <label className="flex items-center gap-4 rounded-[14px] border hair px-4 py-3 cursor-pointer">
        <div className="flex-1">
          <div className="text-[13px] font-medium">{t('settings.closeToTray')}</div>
          <div className="text-[12px] text-[var(--mut)] mt-0.5">
            {IS_MAC ? t('settings.closeToTrayDescMac') : t('settings.closeToTrayDesc')}
          </div>
        </div>
        <input type="checkbox" className="swc" checked={closeToTray} onChange={(e) => onCloseToTray(e.target.checked)} />
      </label>
    </>
  );
};

const SecuritySection: React.FC<{
  autoLock: number;
  onAutoLock: (n: number) => void;
  onToast: (msg: string, level?: ToastLevel) => void;
}> = ({ autoLock, onAutoLock, onToast }) => {
  const { t } = useI18n();
  const [oldPwd, setOldPwd] = useState('');
  const [newPwd, setNewPwd] = useState('');
  const [newPwd2, setNewPwd2] = useState('');
  const [pwdBusy, setPwdBusy] = useState(false);
  const [pwdErr, setPwdErr] = useState('');
  const [bio, setBio] = useState<BiometricStatus | null>(null);
  const [bioPwd, setBioPwd] = useState('');
  const [bioAsk, setBioAsk] = useState(false);
  const [bioBusy, setBioBusy] = useState(false);
  const [restoreFile, setRestoreFile] = useState('');
  const [restorePwd, setRestorePwd] = useState('');
  const [restoreBusy, setRestoreBusy] = useState(false);
  const [autoBackups, setAutoBackups] = useState<VaultAutoBackup[]>([]);

  useEffect(() => {
    api.getBiometricStatus().then(setBio).catch(() => setBio(null));
    api.listVaultAutoBackups().then((list) => setAutoBackups(list || [])).catch(() => setAutoBackups([]));
  }, []);

  const changePassword = async () => {
    setPwdErr('');
    if (newPwd.length < 4) return setPwdErr(t('settings.sec.pwdTooShort'));
    if (newPwd !== newPwd2) return setPwdErr(t('settings.sec.pwdMismatch'));
    setPwdBusy(true);
    try {
      await api.changeMasterPassword(oldPwd, newPwd);
      setOldPwd('');
      setNewPwd('');
      setNewPwd2('');
      onToast(t('settings.sec.pwdChanged'));
    } catch (e: any) {
      setPwdErr(errorText(e));
    } finally {
      setPwdBusy(false);
    }
  };

  const toggleBio = async (on: boolean) => {
    if (!on) {
      await api.disableBiometricUnlock().catch(() => {});
      setBio(await api.getBiometricStatus());
      onToast(t('settings.sec.bioOff'));
      return;
    }
    setBioAsk(true);
  };

  const enableBio = async () => {
    setBioBusy(true);
    try {
      await api.enableBiometricUnlock(bioPwd);
      setBioPwd('');
      setBioAsk(false);
      setBio(await api.getBiometricStatus());
      onToast(t('settings.sec.bioOn'));
    } catch (e: any) {
      onToast(errorText(e), 'error');
    } finally {
      setBioBusy(false);
    }
  };

  const exportBackup = async () => {
    try {
      const path = await api.exportVaultBackup();
      if (path) onToast(t('settings.sec.backupSaved', { path }));
    } catch (e: any) {
      onToast(errorText(e), 'error');
    }
  };

  const pickRestore = async () => {
    try {
      const p = await api.pickVaultBackupFile();
      if (p) setRestoreFile(p);
    } catch (e: any) {
      onToast(errorText(e), 'error');
    }
  };

  const restore = async () => {
    setRestoreBusy(true);
    try {
      const res = await api.importVaultBackup(restoreFile, restorePwd);
      setRestorePwd('');
      onToast(t('settings.sec.restored', { kept: res.keptPath || '-' }));
      // The workspace changed under the app; reload to pick up the restored data.
      window.setTimeout(() => window.location.reload(), 900);
    } catch (e: any) {
      onToast(errorText(e), 'error');
      setRestoreBusy(false);
    }
  };

  return (
    <>
      <div>
        <label className="label" htmlFor="settings-autolock">
          {t('modals.settings.autoLock')}
        </label>
        <select id="settings-autolock" className="field" value={autoLock} onChange={(e) => onAutoLock(Number(e.target.value))}>
          {AUTO_LOCK_OPTIONS.map((m) => (
            <option key={m} value={m}>
              {m === 0 ? t('settings.sec.autoLockNever') : t('modals.settings.autoLockOption', { m })}
            </option>
          ))}
        </select>
        <div className="mt-1.5 text-[12px] text-[var(--mut)]">
          {autoLock === 0 ? t('settings.sec.autoLockNeverHint') : t('modals.settings.autoLockHint')}
        </div>
      </div>

      {bio?.supported && (
        <div className="rounded-[14px] border hair px-4 py-3">
          <label className="flex items-center gap-4 cursor-pointer">
            <div className="flex-1">
              <div className="text-[13px] font-medium">{t('settings.sec.bioTitle')}</div>
              <div className="text-[12px] text-[var(--mut)] mt-0.5">
                {bio.available ? t('settings.sec.bioDesc') : t('settings.sec.bioUnavailable')}
              </div>
            </div>
            <input
              type="checkbox"
              className="swc"
              disabled={!bio.available && !bio.enrolled}
              checked={bio.enrolled}
              onChange={(e) => toggleBio(e.target.checked)}
            />
          </label>
          {bioAsk && (
            <div className="mt-3 flex items-center gap-2">
              <input
                type="password"
                className="field flex-1"
                autoFocus
                placeholder={t('settings.sec.bioPwdPh')}
                value={bioPwd}
                onChange={(e) => setBioPwd(e.target.value)}
                onKeyDown={(e) => e.key === 'Enter' && bioPwd && enableBio()}
              />
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => setBioAsk(false)}>
                {t('common.cancel')}
              </button>
              <button type="button" className="btn btn-primary btn-sm" disabled={!bioPwd || bioBusy} onClick={enableBio}>
                {t('settings.sec.bioEnable')}
              </button>
            </div>
          )}
        </div>
      )}

      <div className="rounded-[14px] border hair px-4 py-3 space-y-2.5">
        <div className="text-[13px] font-medium">{t('settings.sec.changePwd')}</div>
        <input type="password" className="field" placeholder={t('settings.sec.oldPwd')} value={oldPwd} onChange={(e) => setOldPwd(e.target.value)} />
        <div className="grid grid-cols-2 gap-2">
          <input type="password" className="field" placeholder={t('settings.sec.newPwd')} value={newPwd} onChange={(e) => setNewPwd(e.target.value)} />
          <input type="password" className="field" placeholder={t('settings.sec.newPwd2')} value={newPwd2} onChange={(e) => setNewPwd2(e.target.value)} />
        </div>
        {pwdErr && <div className="bn-err rounded-[10px] px-3 py-2 text-[12.5px]">{pwdErr}</div>}
        <div className="flex justify-end">
          <button type="button" className="btn btn-secondary btn-sm" disabled={pwdBusy || !oldPwd || !newPwd} onClick={changePassword}>
            {pwdBusy ? t('common.saving') : t('settings.sec.changePwdBtn')}
          </button>
        </div>
      </div>

      <div className="rounded-[14px] border hair px-4 py-3 space-y-2.5">
        <div className="flex items-center gap-3">
          <div className="flex-1">
            <div className="text-[13px] font-medium">{t('settings.sec.backup')}</div>
            <div className="text-[12px] text-[var(--mut)] mt-0.5">{t('settings.sec.backupDesc')}</div>
          </div>
          <button type="button" className="btn btn-secondary btn-sm shrink-0" onClick={exportBackup}>
            <Icon name="download" className="w-3.5 h-3.5" />
            <span>{t('settings.sec.exportBtn')}</span>
          </button>
        </div>
        <div className="border-t hair pt-2.5">
          <div className="text-[13px] font-medium">{t('settings.sec.autoBackups')}</div>
          <div className="text-[12px] text-[var(--mut)] mt-0.5">{t('settings.sec.autoBackupsDesc')}</div>
          {autoBackups.length === 0 ? (
            <div className="mt-2 text-[12px] text-[var(--mut)]">{t('settings.sec.autoBackupsEmpty')}</div>
          ) : (
            <div className="mt-2 max-h-36 overflow-y-auto scroll rounded-[10px] border hair divide">
              {autoBackups.map((b) => {
                const selected = restoreFile === b.path;
                const kindLabel =
                  b.kind === 'guard'
                    ? t('settings.sec.autoBackupKindGuard')
                    : b.kind === 'daily'
                      ? t('settings.sec.autoBackupKindDaily')
                      : b.kind === 'weekly'
                        ? t('settings.sec.autoBackupKindWeekly')
                        : t('settings.sec.autoBackupKindPrev');
                const sizeKB = b.size >= 1024 ? `${(b.size / 1024).toFixed(1)} KB` : `${b.size} B`;
                const ts = new Date(b.modTime * 1000).toLocaleString(localeTag());
                return (
                  <div key={b.path} className="flex items-center gap-2 px-3 py-1.5 text-[12px]">
                    <span
                      className={`px-1.5 py-0.5 rounded text-[10.5px] font-medium shrink-0 ${
                        b.kind === 'guard'
                          ? 'bg-[var(--warn)]/15 text-[var(--warn)]'
                          : 'bg-[var(--s2)] text-[var(--mut)]'
                      }`}
                    >
                      {kindLabel}
                    </span>
                    <span className="mono text-[11.5px] text-[var(--foreground)] truncate flex-1" title={b.name}>
                      {ts}
                    </span>
                    <span className="num text-[11px] text-[var(--mut)] shrink-0">{sizeKB}</span>
                    <button
                      type="button"
                      className={`btn btn-sm shrink-0 ${selected ? 'btn-primary' : 'btn-ghost'}`}
                      onClick={() => setRestoreFile(b.path)}
                    >
                      {selected ? t('settings.sec.autoBackupSelected') : t('settings.sec.autoBackupSelect')}
                    </button>
                  </div>
                );
              })}
            </div>
          )}
        </div>
        <div className="border-t hair pt-2.5">
          <div className="text-[13px] font-medium">{t('settings.sec.restore')}</div>
          <div className="text-[12px] text-[var(--mut)] mt-0.5">{t('settings.sec.restoreDesc')}</div>
          <div className="mt-2 flex items-center gap-2">
            <button type="button" className="btn btn-secondary btn-sm shrink-0" onClick={pickRestore}>
              {t('settings.sec.pickFile')}
            </button>
            <span className="mono text-[12px] text-[var(--mut)] truncate">{restoreFile || t('settings.sec.noFile')}</span>
          </div>
          {restoreFile && (
            <div className="mt-2 flex items-center gap-2">
              <input
                type="password"
                className="field flex-1"
                placeholder={t('settings.sec.backupPwdPh')}
                value={restorePwd}
                onChange={(e) => setRestorePwd(e.target.value)}
              />
              <button type="button" className="btn btn-danger btn-sm" disabled={!restorePwd || restoreBusy} onClick={restore}>
                {restoreBusy ? t('common.loading') : t('settings.sec.restoreBtn')}
              </button>
            </div>
          )}
        </div>
      </div>
    </>
  );
};

const AboutSection: React.FC<{ onToast: (msg: string, level?: ToastLevel) => void }> = ({ onToast }) => {
  const { t } = useI18n();
  const [info, setInfo] = useState<AppInfo | null>(null);
  const [upd, setUpd] = useState<UpdateCheckResult | null>(null);
  const [checking, setChecking] = useState(false);

  useEffect(() => {
    api.getAppInfo().then(setInfo).catch(() => {});
  }, []);

  const check = async () => {
    setChecking(true);
    try {
      setUpd(await api.checkForUpdate());
    } catch (e: any) {
      onToast(errorText(e), 'error');
    } finally {
      setChecking(false);
    }
  };

  return (
    <div className="space-y-3">
      <div className="rounded-[14px] border hair divide">
        <Row label={t('settings.about.version')} value={info ? `v${info.version}${info.commit ? ` (${info.commit})` : ''}` : '…'} />
        <Row label={t('settings.about.dataDir')} value={info?.dataDir || '…'} mono />
        <Row label={t('settings.about.license')} value="AGPL-3.0 · SSHPanel Community" />
      </div>
      <div className="flex items-center gap-2">
        <button type="button" className="btn btn-secondary btn-sm" disabled={checking} onClick={check}>
          <Icon name="refresh" className="w-3.5 h-3.5" />
          <span>{checking ? t('settings.about.checking') : t('settings.about.check')}</span>
        </button>
        {info && (
          <button type="button" className="btn btn-ghost btn-sm" onClick={() => api.openExternalURL(info.releases).catch(() => {})}>
            {t('settings.about.releases')}
          </button>
        )}
      </div>
      {upd && (
        <div className={`rounded-xl px-3.5 py-2.5 text-[13px] ${upd.hasUpdate ? 'bn-warn' : 'bn-ok'}`}>
          {upd.hasUpdate ? (
            <div className="flex items-center gap-3">
              <span className="flex-1">{t('settings.about.newVersion', { latest: upd.latest, current: upd.current })}</span>
              <button type="button" className="btn btn-secondary btn-sm" onClick={() => api.openExternalURL(upd.url).catch(() => {})}>
                {t('settings.about.download')}
              </button>
            </div>
          ) : (
            t('settings.about.upToDate', { current: upd.current })
          )}
        </div>
      )}
      <div className="text-[12px] text-[var(--mut)]">{t('settings.about.privacy')}</div>
    </div>
  );
};

const Row: React.FC<{ label: string; value: string; mono?: boolean }> = ({ label, value, mono }) => (
  <div className="flex items-center gap-3 px-4 py-2.5 text-[13px]">
    <span className="text-[var(--mut)] w-28 shrink-0">{label}</span>
    <span className={`min-w-0 truncate selectable ${mono ? 'mono text-[12px]' : ''}`} title={value}>
      {value}
    </span>
  </div>
);
