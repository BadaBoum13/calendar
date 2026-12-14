import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from 'react'

const cx = (...parts: (string | false | undefined)[]) => parts.filter(Boolean).join(' ')

export const inputCls =
  'w-full min-h-10 rounded-lg border border-line bg-card px-3 py-2 text-base text-fg sm:min-h-0 sm:text-sm shadow-xs outline-none transition ' +
  'placeholder:text-muted/70 focus:border-accent focus:ring-2 focus:ring-accent/30 disabled:cursor-not-allowed disabled:opacity-60'

const variants = {
  default: 'border border-line bg-card hover:border-accent hover:text-accent',
  primary: 'border border-accent bg-accent text-white hover:brightness-110 hover:shadow-md hover:shadow-accent/30',
  danger: 'border border-bad/60 text-bad hover:bg-bad/10',
  link: 'px-1 py-0.5 text-accent hover:underline',
  ghost: 'border border-transparent hover:bg-fg/5',
} as const

export function Button({ variant = 'default', className, type = 'button', ...rest }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: keyof typeof variants }) {
  return (
    <button
      type={type}
      className={cx(
        'inline-flex min-h-10 items-center justify-center gap-1.5 rounded-lg text-sm font-medium sm:min-h-0 transition active:scale-[.97] disabled:pointer-events-none disabled:opacity-50',
        'focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accent',
        variant !== 'link' && 'px-3.5 py-2',
        variants[variant], className)}
      {...rest}
    />
  )
}

export function Field({ label, children, className }: { label: ReactNode; children: ReactNode; className?: string }) {
  return (
    <label className={cx('block text-sm text-muted', className)}>
      <span className="mb-1 block">{label}</span>
      {children}
    </label>
  )
}

export function Check({ label, className, ...rest }: { label: ReactNode } & InputHTMLAttributes<HTMLInputElement>) {
  return (
    <label className={cx('flex min-h-8 items-center gap-2 text-sm text-fg', className)}>
      <input type="checkbox" className="size-5 accent-accent sm:size-4" {...rest} />
      {label}
    </label>
  )
}

export const Hint = ({ children, className }: { children: ReactNode; className?: string }) => <p className={cx('text-xs text-muted', className)}>{children}</p>
export const ErrorText = ({ children }: { children: ReactNode }) => <p role="alert" className="text-sm text-bad">{children}</p>
export const Card = ({ children, className }: { children: ReactNode; className?: string }) => (
  <div className={cx('rounded-xl border border-line bg-card p-5 shadow-sm', className)}>{children}</div>
)
