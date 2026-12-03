export function Brand() {
  return (
    <span className="brand">
      <span className="brand-mark" aria-hidden="true">
        <i />
        <i />
        <i />
        <i />
      </span>
      方庭管理台
    </span>
  )
}

export function Avatar({ name, id }: { name: string; id: number }) {
  return (
    <span className={'avatar tone-' + (id % 4)} aria-hidden="true">
      {Array.from(name.trim())[0]?.toUpperCase() || 'U'}
    </span>
  )
}
