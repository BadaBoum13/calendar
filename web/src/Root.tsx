import { WebStorageStateStore } from 'oidc-client-ts'
import { useEffect, useMemo, useState } from 'react'
import { AuthProvider, type AuthProviderProps } from 'react-oidc-context'
import App from './App.tsx'
import { loadConfig, type PublicConfig } from './api'
import { Button, Card } from './ui'

function oidcSettings(cfg: PublicConfig): AuthProviderProps {
  const origin = window.location.origin
  return {
    authority: cfg.authority.replace(/\/$/, ''), // endpoints come from /.well-known/openid-configuration
    client_id: cfg.clientId,
    redirect_uri: origin,
    post_logout_redirect_uri: origin,
    scope: 'openid profile email',
    response_type: 'code', // authorization code + PKCE: no secret in the browser
    // Auth0 only issues a JWT for our API when asked for its audience; Keycloak adds it with a mapper
    extraQueryParams: cfg.provider === 'auth0' ? { audience: cfg.audience } : undefined,
    userStore: new WebStorageStateStore({ store: window.localStorage }),
    automaticSilentRenew: true,
    // drop ?code=...&state=... from the address bar once the login is processed
    onSigninCallback: () => window.history.replaceState({}, document.title, window.location.pathname),
  }
}

export default function Root() {
  const [cfg, setCfg] = useState<PublicConfig>()
  const [error, setError] = useState('')
  useEffect(() => { loadConfig().then(setCfg).catch((e: Error) => setError(e.message)) }, [])
  const settings = useMemo(() => (cfg ? oidcSettings(cfg) : undefined), [cfg])

  if (error) {
    return (
      <div className="grid min-h-dvh place-items-center p-4">
        <Card className="max-w-sm space-y-3 text-center">
          <p className="text-bad">{error}</p>
          <Button onClick={() => location.reload()}>Retry</Button>
        </Card>
      </div>
    )
  }
  if (!cfg || !settings) return null
  return (
    <AuthProvider {...settings}>
      <App config={cfg} />
    </AuthProvider>
  )
}
