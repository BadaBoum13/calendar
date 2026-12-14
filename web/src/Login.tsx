import { CalendarIcon } from './icons'
import { Button, Card, ErrorText } from './ui'

export default function Login({ onLogin, error }: { onLogin: () => void; error?: string }) {
  return (
    <div className="grid min-h-dvh place-items-center bg-linear-to-br from-accent/15 via-bg to-bg p-4">
      <Card className="w-full max-w-sm animate-pop space-y-4 text-center">
        <div className="mx-auto grid size-12 place-items-center rounded-2xl bg-accent text-white shadow-lg shadow-accent/30"><CalendarIcon className="size-7" /></div>
        <div>
          <h1 className="text-2xl font-bold">Calendar</h1>
          <p className="text-sm text-muted">Shared calendars that learn your habits</p>
        </div>
        {error && <ErrorText>{error}</ErrorText>}
        <Button variant="primary" className="w-full" onClick={onLogin}>Log in or sign up</Button>
      </Card>
    </div>
  )
}
