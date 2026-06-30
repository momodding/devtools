import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  AddAccountFromQRImage,
  AddAccountFromURI,
  AddAIProviderWithBudgetThreshold,
  AddLiteLLMProvider,
  CaptureScreenAndAddAccount,
  CompleteAIProviderLogin,
  CopyTotpCode,
  DeleteAccount,
  DeleteSshConfig,
  ForceNextPeriod,
  OpenExternalURL,
  RefreshAIProviderUsage,
  RunSshConfig,
  SetAIProviderBudgetThreshold,
  SetCloseAction,
  SetLaunchAtLogin,
  SignOutAIProvider,
  Snapshot,
  StartAIProviderLogin,
  UpsertSshConfig,
} from '../bindings/devtools-wails/app'
import { AIProviderStatus, CloseAction, Terminal, type AIProviderState, type AISupportedProvider } from '../bindings/devtools-wails/internal/model/models'
import type { Snapshot as AppSnapshot } from '../bindings/devtools-wails/internal/state/models'

type Tab = 'totp' | 'copilot' | 'ssh' | 'settings'

type SshDraft = {
  name: string
  host: string
  user: string
  port: number
  password: string
  identityFile: string
  identityPassphrase: string
}

const tabs: Array<{ key: Tab; label: string }> = [
  { key: 'totp', label: 'TOTP' },
  { key: 'copilot', label: 'AI Session' },
  { key: 'ssh', label: 'SSH' },
  { key: 'settings', label: 'Settings' },
]

const initialSshDraft: SshDraft = { name: '', host: '', user: '', port: 22, password: '', identityFile: '', identityPassphrase: '' }

const formatWindowValue = (window: { unit?: string }, value: number) =>
  window.unit === 'usd' ? `$${value.toFixed(4)}` : `${value}`
const formatBudgetThreshold = (value?: number) => value && value > 0 ? `$${value.toFixed(4)}` : '-'

export default function App() {
  const [tab, setTab] = useState<Tab>('totp')
  const [snap, setSnap] = useState<AppSnapshot>()
  const [uri, setUri] = useState('')
  const [sshDraft, setSshDraft] = useState<SshDraft>(initialSshDraft)
  const [globalError, setGlobalError] = useState('')
  const [status, setStatus] = useState('')
  const [busy, setBusy] = useState(false)
  const [callbackByProvider, setCallbackByProvider] = useState<Record<string, string>>({})
  const [addProviderID, setAddProviderID] = useState('')
  const [newProviderThresholdUSD, setNewProviderThresholdUSD] = useState('')
  const [litellmBaseURL, setLiteLLMBaseURL] = useState('')
  const [litellmAPIKey, setLiteLLMAPIKey] = useState('')
  const [litellmThresholdUSD, setLiteLLMThresholdUSD] = useState('10')
  const [thresholdDraftByProvider, setThresholdDraftByProvider] = useState<Record<string, string>>({})
  const [announcedBudgetAlerts, setAnnouncedBudgetAlerts] = useState<Record<string, string>>({})
  const runAction = useCallback(async (label: string, fn: () => Promise<void>) => {
    setBusy(true)
    setStatus(label)
    setGlobalError('')
    try {
      await fn()
      setStatus(`${label} complete`)
    } catch (error: unknown) {
      const message = error instanceof Error ? error.message : String(error)
      setGlobalError(message)
      setStatus(`${label} failed`)
    } finally {
      setBusy(false)
    }
  }, [])

  const refresh = useCallback(async () => {
    try {
      setSnap(await Snapshot())
      setGlobalError('')
    } catch (error: unknown) {
      setGlobalError(error instanceof Error ? error.message : String(error))
    }
  }, [])

  useEffect(() => {
    refresh()
    const timer = window.setInterval(refresh, 1000)
    return () => window.clearInterval(timer)
  }, [refresh])

  const totpByID = useMemo(() => {
    const map = new Map<string, { code: string; secondsRemaining: number }>()
    for (const item of snap?.totpSnapshots ?? []) {
      map.set(item.account.id, { code: item.code, secondsRemaining: item.secondsRemaining })
    }
    return map
  }, [snap])

  const providers = (snap?.aiProviders ?? []) as AIProviderState[]
  const supportedProviders = (snap?.supportedAIProviders ?? []) as AISupportedProvider[]
  const addableProviders = supportedProviders
  useEffect(() => {
    if (!addProviderID && addableProviders.length > 0) {
      setAddProviderID(addableProviders[0].id)
    }
  }, [addProviderID, addableProviders])

  const addingLiteLLM = addProviderID === 'litellm'

  useEffect(() => {
    const provider = providers.find((item) => item.budgetAlert)
    if (!provider?.budgetAlert) return
    const key = `${provider.id}:${provider.fetchedAtMs ?? 0}:${provider.budgetAlert.thresholdUsd}`
    if (announcedBudgetAlerts[key]) return
    setStatus(provider.budgetAlert.message)
    setAnnouncedBudgetAlerts((prev) => (
      prev[key]
        ? prev
        : { ...prev, [key]: provider.budgetAlert!.message }
    ))
  }, [announcedBudgetAlerts, providers])

  const copyText = useCallback(async (text: string) => {
    if (!text) return
    await navigator.clipboard.writeText(text)
    setStatus('Copied to clipboard')
  }, [])

  const addByImage = useCallback(async (file: File) => {
    const data = await new Promise<string>((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(String(reader.result || ''))
      reader.onerror = () => reject(reader.error)
      reader.readAsDataURL(file)
    })
    await AddAccountFromQRImage(data)
    await refresh()
  }, [refresh])

  const settings = snap?.settings
  const sshRuntime = snap?.sshRuntime
  const sshReady = Boolean(sshRuntime?.ready)

  const screenCapturePermissionGranted = snap?.screenCapturePermissionGranted === true
  return (
    <div className="app-shell">
      <header className="app-header">
        <div>
          <h1>DevTools</h1>
          <p>TOTP, AI session usage, and SSH in one secure menu utility.</p>
        </div>
        <button className="btn ghost" type="button" onClick={() => runAction('Refreshing data', refresh)} disabled={busy}>
          Refresh
        </button>
      </header>

      <nav className="tabs" aria-label="Sections">
        {tabs.map(({ key, label }) => (
          <button
            key={key}
            type="button"
            className={`tab ${tab === key ? 'active' : ''}`}
            aria-current={tab === key ? 'page' : undefined}
            onClick={() => setTab(key)}
          >
            {label}
          </button>
        ))}
      </nav>

      <div className="status-row" role="status" aria-live="polite">
        {busy ? <span className="badge busy">Working</span> : <span className="badge idle">Ready</span>}
        <span>{status || 'Idle'}</span>
      </div>
      {globalError && <div className="error-banner">{globalError}</div>}

      <main className="panel">
        {tab === 'totp' && (
          <section className="stack">
            <div className="toolbar responsive">
              <input
                value={uri}
                onChange={(event) => setUri(event.target.value)}
                placeholder="otpauth://..."
                className="text-input"
              />
              <button
                className="btn"
                type="button"
                disabled={!uri.trim() || busy}
                onClick={() => runAction('Adding URI account', async () => {
                  await AddAccountFromURI(uri.trim())
                  setUri('')
                  await refresh()
                })}
              >
                Add URI
              </button>
              <label className="btn ghost file-input">
                Upload QR
                <input
                  type="file"
                  accept="image/*"
                  onChange={(event) => {
                    const file = event.currentTarget.files?.[0]
                    if (!file) return
                    void runAction('Importing QR image', async () => {
                      await addByImage(file)
                    })
                    event.currentTarget.value = ''
                  }}
                  disabled={busy}
                />
              </label>
              <button
                className="btn ghost"
                type="button"
                onClick={() => runAction('Capturing screen QR', async () => {
                  await CaptureScreenAndAddAccount()
                  await refresh()
                })}
                disabled={busy || !screenCapturePermissionGranted}
                title={!screenCapturePermissionGranted ? 'Requires macOS screen capture permission' : undefined}
              >
                Screen Capture
              </button>
            </div>

            {(snap?.accounts?.length ?? 0) === 0 ? (
              <div className="empty-state">No TOTP accounts yet. Add URI, upload QR, or capture screen.</div>
            ) : (
              <div className="card-list">
                {(snap?.accounts ?? []).map((account) => {
                  const snapshot = totpByID.get(account.id)
                  const period = account.period || 30
                  const remaining = snapshot?.secondsRemaining ?? 0
                  const percent = Math.max(0, Math.min(100, Math.round((remaining / period) * 100)))

                  return (
                    <article key={account.id} className="card">
                      <div className="card-head">
                        <div>
                          <h3>{account.issuer || account.label}</h3>
                          <p>{account.label}</p>
                        </div>
                        <div className="timer-pill">{remaining}s</div>
                      </div>
                      <div className="code-row">
                        <code>{snapshot?.code || '------'}</code>
                        <progress max={100} value={percent} aria-label="Code time remaining" />
                      </div>
                      <div className="row-actions">
                        <button className="btn" type="button" onClick={async () => copyText(snapshot?.code || (await CopyTotpCode(account.id)))}>
                          Copy
                        </button>
                        <button
                          className="btn ghost"
                          type="button"
                          onClick={() => runAction('Forcing next period', async () => {
                            const next = await ForceNextPeriod(account.id)
                            await copyText(next)
                            await refresh()
                          })}
                          disabled={busy}
                        >
                          Next + Copy
                        </button>
                        <button
                          className="btn danger"
                          type="button"
                          onClick={() => runAction('Deleting account', async () => {
                            await DeleteAccount(account.id)
                            await refresh()
                          })}
                          disabled={busy}
                        >
                          Delete
                        </button>
                      </div>
                    </article>
                  )
                })}
              </div>
            )}
          </section>
        )}

        {tab === 'copilot' && (
          <section className="stack provider-stack">
            <div className="provider-add-row">
              <select
                className="select-input"
                value={addProviderID}
                onChange={(event) => setAddProviderID(event.target.value)}
                disabled={busy || addableProviders.length === 0}
              >
                {addableProviders.map((provider) => (
                  <option key={provider.id} value={provider.id}>{provider.name}</option>
                ))}
              </select>
              {addingLiteLLM ? (
                <>
                  <input
                    className="text-input"
                    placeholder="LiteLLM base URL"
                    value={litellmBaseURL}
                    onChange={(event) => setLiteLLMBaseURL(event.target.value)}
                  />
                  <input
                    className="text-input"
                    type="password"
                    placeholder="LiteLLM user API key"
                    value={litellmAPIKey}
                    onChange={(event) => setLiteLLMAPIKey(event.target.value)}
                  />
                  <input
                    className="text-input"
                    type="number"
                    min="0.01"
                    step="0.01"
                    placeholder="Budget threshold USD"
                    value={litellmThresholdUSD}
                    onChange={(event) => setLiteLLMThresholdUSD(event.target.value)}
                  />
                </>
              ) : (
                <input
                  className="text-input"
                  type="number"
                  min="0"
                  step="0.01"
                  placeholder="Budget threshold USD (optional)"
                  value={newProviderThresholdUSD}
                  onChange={(event) => setNewProviderThresholdUSD(event.target.value)}
                />
              )}
              <button
                className="btn"
                type="button"
                disabled={busy || !addProviderID || (addingLiteLLM && (!litellmBaseURL.trim() || !litellmAPIKey.trim() || !(Number(litellmThresholdUSD) > 0)))}
                onClick={() => runAction('Adding AI provider', async () => {
                  if (addingLiteLLM) {
                    await AddLiteLLMProvider(litellmBaseURL.trim(), litellmAPIKey.trim(), Number(litellmThresholdUSD))
                    setLiteLLMAPIKey('')
                  } else {
                    await AddAIProviderWithBudgetThreshold(addProviderID, Number(newProviderThresholdUSD || 0))
                    setNewProviderThresholdUSD('')
                  }
                  await refresh()
                })}
              >
                Add Provider
              </button>
            </div>
            {providers.map((provider) => {
              const isCopilot = provider.providerId === 'copilot'
              const isLiteLLM = provider.providerId === 'litellm'
              const flow = provider.loginFlow
              const canSignOut = provider.status === AIProviderStatus.AIProviderReady || provider.status === AIProviderStatus.AIProviderFetching
              const removeOrSignOutLabel = canSignOut ? 'Sign Out' : 'Remove'
              const removeOrSignOutAction = canSignOut ? 'Signing out' : 'Removing'
              const hasThresholdDraft = Object.prototype.hasOwnProperty.call(thresholdDraftByProvider, provider.id)
              const thresholdInput = hasThresholdDraft ? thresholdDraftByProvider[provider.id] : (provider.budgetThresholdUsd ? String(provider.budgetThresholdUsd) : '')
              const thresholdValue = Number(thresholdInput.trim() || 0)
              const thresholdInvalid = !Number.isFinite(thresholdValue) || thresholdValue < 0
              const currentThreshold = provider.budgetThresholdUsd || 0
              const thresholdUnchanged = !thresholdInvalid && thresholdValue === currentThreshold
              return (
                <article className="card provider-card" key={provider.id}>
                  <div className="card-head">
                    <div>
                      <h3>{provider.name}</h3>
                      <p>{provider.plan || '-'}</p>
                      <p>Budget threshold: {formatBudgetThreshold(provider.budgetThresholdUsd)}</p>
                    </div>
                    <div className="timer-pill">{provider.status}</div>
                  </div>

                  {provider.budgetAlert && <div className="warning-banner" role="alert">{provider.budgetAlert.message}</div>}

                  {(provider.windows ?? []).map((window) => {
                    const usedValue = formatWindowValue(window, window.used)
                    const totalValue = formatWindowValue(window, window.total)
                    const remainingValue = formatWindowValue(window, window.remaining)
                    const unknownUsageText = window.unit === 'usd' ? `${usedValue} spent` : `${window.remainingPercent.toFixed(2)}% remaining`
                    return (
                      <div className="provider-window" key={`${provider.id}-${window.key}`}>
                        <div className="provider-window-head">
                          <strong>{window.label}</strong>
                          <span>{window.total > 0 ? `${window.usedPercent.toFixed(2)}% used` : unknownUsageText}</span>
                        </div>
                        <p>
                          {window.unlimited
                            ? 'Unlimited'
                            : window.total > 0
                              ? `${usedValue}/${totalValue} used · ${remainingValue} remaining`
                              : unknownUsageText}
                        </p>
                        <progress max={100} value={window.usedPercent} />
                        <div className="provider-window-meta">
                          <span>{window.total > 0 ? `${window.remainingPercent.toFixed(2)}% remaining` : unknownUsageText}</span>
                          <span>{window.resetAtIso ? `Reset: ${window.resetAtIso}` : 'Reset: -'}</span>
                        </div>
                      </div>
                    )
                  })}

                  {(provider.windows ?? []).length === 0 && <div className="empty-state">No usage snapshot yet.</div>}

                  <div className="provider-oauth">
                    <input
                      className="text-input"
                      type="number"
                      min="0"
                      step="0.01"
                      value={thresholdInput}
                      onChange={(event) => setThresholdDraftByProvider((prev) => ({ ...prev, [provider.id]: event.target.value }))}
                    />
                    <button
                      className="btn ghost"
                      type="button"
                      disabled={busy || thresholdInvalid || thresholdUnchanged}
                      onClick={() => runAction(`Saving ${provider.name} budget`, async () => {
                        await SetAIProviderBudgetThreshold(provider.id, Number((thresholdDraftByProvider[provider.id] || '').trim() || 0))
                        setThresholdDraftByProvider((prev) => {
                          const next = { ...prev }
                          delete next[provider.id]
                          return next
                        })
                        await refresh()
                      })}
                    >
                      Save Budget
                    </button>
                  </div>

                  {flow && flow.userCode && (
                    <article className="card">
                      <h3>Device flow pending</h3>
                      <p>User code: <strong>{flow.userCode}</strong></p>
                      <button
                        className="btn ghost"
                        type="button"
                        onClick={() => runAction('Opening Copilot verification page', async () => {
                          const openURL = flow.verificationUriComplete || flow.verificationUri
                          if (openURL) await OpenExternalURL(openURL)
                        })}
                      >
                        Open Verification URL
                      </button>
                    </article>
                  )}

                  {flow?.method === 'OAUTH_CODE_PKCE' && (
                    <div className="provider-oauth">
                      <button
                        className="btn ghost"
                        type="button"
                        onClick={() => runAction(`Opening ${provider.name} OAuth`, async () => {
                          if (flow.startUrl) await OpenExternalURL(flow.startUrl)
                        })}
                      >
                        Open OAuth Login
                      </button>
                      <input
                        className="text-input"
                        placeholder={flow.callbackHint || 'Paste callback URL or code'}
                        value={callbackByProvider[provider.id] || ''}
                        onChange={(event) => setCallbackByProvider((prev) => ({ ...prev, [provider.id]: event.target.value }))}
                      />
                      <button
                        className="btn"
                        type="button"
                        disabled={busy || !(callbackByProvider[provider.id] || '').trim()}
                        onClick={() => runAction(`Completing ${provider.name} login`, async () => {
                          await CompleteAIProviderLogin(provider.id, (callbackByProvider[provider.id] || '').trim())
                          setCallbackByProvider((prev) => ({ ...prev, [provider.id]: '' }))
                          await refresh()
                        })}
                      >
                        Complete Login
                      </button>
                    </div>
                  )}

                  <div className="row-actions">
                    {!canSignOut && !isLiteLLM && (
                      <button
                        className="btn"
                        type="button"
                        disabled={busy}
                        onClick={() => runAction(`Starting ${provider.name} login`, async () => {
                          const started = await StartAIProviderLogin(provider.id)
                          if (started.method === 'DEVICE_CODE') {
                            const openURL = started.verificationUriComplete || started.verificationUri
                            if (openURL) await OpenExternalURL(openURL)
                          } else if (started.startUrl) {
                            await OpenExternalURL(started.startUrl)
                          }
                          await refresh()
                        })}
                      >
                        {isCopilot ? 'Login with GitHub' : 'Connect'}
                      </button>
                    )}
                    <button
                      className="btn ghost"
                      type="button"
                      onClick={() => runAction(`Refreshing ${provider.name} usage`, async () => {
                        await RefreshAIProviderUsage(provider.id)
                      })}
                      disabled={busy}
                    >
                      Refresh
                    </button>
                    <button
                      className="btn danger"
                      type="button"
                      onClick={() => runAction(`${removeOrSignOutAction} ${provider.name}`, async () => {
                        await SignOutAIProvider(provider.id)
                        await refresh()
                      })}
                      disabled={busy}
                    >
                      {removeOrSignOutLabel}
                    </button>
                  </div>

                  {provider.error && <div className="error-banner">{provider.error}</div>}
                </article>
              )
            })}
          </section>
        )}

        {tab === 'ssh' && (
          <section className="stack">
            {!sshReady && (
              <div className="error-banner">
                Missing SSH runtime dependencies: {(sshRuntime?.missing ?? []).join(', ') || 'unknown'}.
                {sshRuntime?.installHint ? ` Install: ${sshRuntime.installHint}` : ''}
              </div>
            )}
            <div className="ssh-grid">
              <input className="text-input" placeholder="Name" value={sshDraft.name} onChange={(event) => setSshDraft({ ...sshDraft, name: event.target.value })} />
              <input className="text-input" placeholder="Host" value={sshDraft.host} onChange={(event) => setSshDraft({ ...sshDraft, host: event.target.value })} />
              <input className="text-input" placeholder="User" value={sshDraft.user} onChange={(event) => setSshDraft({ ...sshDraft, user: event.target.value })} />
              <input className="text-input" placeholder="Port" type="number" value={sshDraft.port} onChange={(event) => setSshDraft({ ...sshDraft, port: Number(event.target.value || 22) })} />
              <input className="text-input" placeholder="Password" type="password" value={sshDraft.password} onChange={(event) => setSshDraft({ ...sshDraft, password: event.target.value })} />
              <input className="text-input" placeholder="Identity file (optional)" value={sshDraft.identityFile} onChange={(event) => setSshDraft({ ...sshDraft, identityFile: event.target.value })} />
              <input className="text-input" placeholder="Identity passphrase (optional)" type="password" value={sshDraft.identityPassphrase} onChange={(event) => setSshDraft({ ...sshDraft, identityPassphrase: event.target.value })} />
              <button
                className="btn"
                type="button"
                disabled={busy || !sshReady || !sshDraft.name || !sshDraft.host || !sshDraft.user}
                onClick={() => runAction('Saving SSH configuration', async () => {
                  await UpsertSshConfig({
                    ...sshDraft,
                    id: crypto.randomUUID(),
                    terminal: Terminal.TerminalApp,
                    extraArgs: '',
                  })
                  setSshDraft(initialSshDraft)
                  await refresh()
                })}
              >
                Add SSH
              </button>
            </div>

            {(snap?.sshConfigs?.length ?? 0) === 0 ? (
              <div className="empty-state">No SSH configs configured.</div>
            ) : (
              <div className="card-list">
                {snap?.sshConfigs.map((cfg) => (
                  <article className="card" key={cfg.id}>
                    <div className="card-head">
                      <div>
                        <h3>{cfg.name}</h3>
                        <p>{cfg.user}@{cfg.host}:{cfg.port}</p>
                        {cfg.identityFile && <p>Identity: {cfg.identityFile}</p>}
                      </div>
                      <div className="row-actions">
                        <button
                          className="btn"
                          type="button"
                          onClick={() => runAction('Running SSH config', async () => {
                            await RunSshConfig(cfg.id)
                          })}
                          disabled={busy || !sshReady}
                        >
                          Run
                        </button>
                        <button
                          className="btn danger"
                          type="button"
                          onClick={() => runAction('Deleting SSH config', async () => {
                            await DeleteSshConfig(cfg.id)
                            await refresh()
                          })}
                          disabled={busy}
                        >
                          Delete
                        </button>
                      </div>
                    </div>
                  </article>
                ))}
              </div>
            )}
          </section>
        )}

        {tab === 'settings' && (
          <section className="stack settings-stack">
            <label className="switch-row">
              <input
                type="checkbox"
                checked={Boolean(settings?.launchAtLogin)}
                onChange={(event) => runAction('Updating launch at login', async () => {
                  await SetLaunchAtLogin(event.target.checked)
                  await refresh()
                })}
              />
              Launch at login
            </label>
            <label className="stack">
              <span>Close action</span>
              <select
                className="select-input"
                value={settings?.closeAction || CloseAction.HideToMenubar}
                onChange={(event) => runAction('Updating close action', async () => {
                  await SetCloseAction(event.target.value as CloseAction)
                  await refresh()
                })}
              >
                <option value={CloseAction.HideToMenubar}>Hide to menu bar</option>
                <option value={CloseAction.QuitApp}>Quit app</option>
              </select>
            </label>
          </section>
        )}
      </main>
    </div>
  )
}
