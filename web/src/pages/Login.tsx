import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { getOptions, loginLocal, loginWithProvider, returnPath } from '../auth'
import { Banner, Field, Mark } from '../components'
import { sentence } from '../lib/format'
import type { SignInOptions } from '../types'
import { Button } from '@/ui/button'
import { Card, CardContent } from '@/ui/card'
import { Input } from '@/ui/input'

export function LoginPage() {
  const navigate = useNavigate()
  const [options, setOptions] = useState<SignInOptions>()
  const [loadError, setLoadError] = useState<string>()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const redirected = useRef(false)

  useEffect(() => {
    getOptions().then(setOptions, (e: unknown) => setLoadError(e instanceof Error ? e.message : 'Could not load the sign-in settings.'))
  }, [])

  // One identity provider and no password sign-in: nothing to choose.
  useEffect(() => {
    if (!options || redirected.current || options.local_login || options.providers.length !== 1) return
    redirected.current = true
    void loginWithProvider(options.providers[0]!).catch((e: unknown) => setError(e instanceof Error ? e.message : 'Could not start the sign-in.'))
  }, [options])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!username.trim() || !password) return
    setBusy(true)
    setError(undefined)
    try {
      await loginLocal(username.trim(), password)
      navigate(returnPath(), { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not sign in.')
      setPassword('')
    } finally {
      setBusy(false)
    }
  }

  const nobody = options && !options.local_login && options.providers.length === 0
  return (
    <div className="mx-auto mt-[10vh] max-w-md px-4 pb-8">
      <Mark size={44} />
      <h1 className="mt-3.5 mb-4">Sign in to Plinth</h1>
      {loadError && <Banner title="Can't sign in.">{' '}{loadError}</Banner>}
      {!options && !loadError && <p className="text-muted-foreground" role="status">Loading…</p>}
      {error && <Banner title={sentence(error)} />}
      {nobody && (
        <Banner kind="warn" title="Nobody can sign in yet.">
          {' '}Whoever runs Plinth can create the first administrator with <code>plinth bootstrap-admin</code>, or set <code>PLINTH_BOOTSTRAP_ADMIN_PASSWORD</code> and restart.
        </Banner>
      )}
      {options && (options.local_login || options.providers.length > 0) && (
        <Card>
          <CardContent>
            {options.providers.length > 0 && (
              <div className="grid gap-2.5">
                {options.providers.map((p) => (
                  <Button key={p.id} className="h-auto w-full py-2 whitespace-normal" onClick={() => void loginWithProvider(p).catch((e: unknown) => setError(e instanceof Error ? e.message : 'Could not start the sign-in.'))}>
                    Continue with {p.display_name}
                  </Button>
                ))}
              </div>
            )}
            {options.local_login && options.providers.length > 0 && (
              <p className="my-4 flex items-center gap-2.5 text-sm text-muted-foreground before:flex-1 before:border-t after:flex-1 after:border-t" aria-hidden="true">
                <span>or with a password</span>
              </p>
            )}
            {options.local_login && (
              <form onSubmit={submit} noValidate>
                <Field id="login-username" label="Username">
                  <Input id="login-username" type="text" autoComplete="username" autoCapitalize="none" spellCheck={false} value={username} onChange={(e) => setUsername(e.target.value)} />
                </Field>
                <Field id="login-password" label="Password">
                  <Input id="login-password" type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
                </Field>
                <Button type="submit" className="w-full" disabled={busy || !username.trim() || !password}>{busy ? 'Signing in…' : 'Sign in'}</Button>
              </form>
            )}
          </CardContent>
        </Card>
      )}
    </div>
  )
}
