import { useTranslation } from 'react-i18next'

const FIELDS = [
  { name: 'status', required: true },
  { name: 'size_bytes', required: false },
  { name: 'finished_at', required: false },
  { name: 'message', required: false },
] as const

/** Compact reference of the report body (docs/api.md §5). */
export function ReportFieldsReference() {
  const { t } = useTranslation('backups')
  return (
    <section aria-labelledby="report-fields" className="flex flex-col gap-2">
      <h3 id="report-fields" className="text-sm font-semibold text-fg">
        {t('report.fields.title')}
      </h3>
      <dl className="divide-y divide-line-subtle overflow-hidden rounded-md border border-line-subtle text-sm">
        {FIELDS.map((field) => (
          <div key={field.name} className="grid gap-1 px-3 py-2 sm:grid-cols-[10rem_1fr] sm:gap-3">
            <dt className="flex items-center gap-2">
              <code className="font-mono text-xs text-fg">{field.name}</code>
              <span className="text-2xs text-fg-subtle">
                {field.required ? t('report.fields.required') : t('report.fields.optional')}
              </span>
            </dt>
            <dd className="text-xs text-fg-muted">{t(`report.fields.${field.name}`)}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
