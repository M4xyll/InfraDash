import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/ui/ErrorState'
import { SectionHeader } from '@/components/ui/SectionHeader'

import { DailyEnergyCard } from '../components/DailyEnergyCard'
import { EnergyPageHeader } from '../components/EnergyPageHeader'
import { EnergyKpis } from '../components/overview/EnergyKpis'
import { NoSourcesEmpty } from '../components/overview/NoSourcesEmpty'
import { ServersTable } from '../components/overview/ServersTable'
import { UncostedWarning } from '../components/overview/UncostedWarning'
import { useLiveEnergySummary } from '../hooks/useLiveEnergySummary'

/** /energy: live power, costs of the month, daily energy and the servers. */
export function EnergyOverviewPage() {
  const { t } = useTranslation('energy')
  const { query, data } = useLiveEnergySummary()
  const servers = data?.servers
  const noSource = servers !== undefined && servers.every((s) => s.source === null)

  let body
  if (query.isError && !data) {
    body = (
      <div className="panel">
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      </div>
    )
  } else if (noSource && servers.length === 0) {
    // Nothing configured and nothing measured: the page has nothing else to say.
    body = <NoSourcesEmpty />
  } else {
    body = (
      <div className="flex flex-col gap-6">
        {noSource ? <NoSourcesEmpty compact /> : null}
        {data ? <UncostedWarning kwh={data.energy.uncosted_month_to_date_kwh} /> : null}
        <EnergyKpis summary={data} loading={query.isPending} />
        <DailyEnergyCard title={t('daily.title')} />
        <section aria-labelledby="energy-servers-title">
          <SectionHeader
            title={<span id="energy-servers-title">{t('servers.title')}</span>}
            description={t('servers.description')}
          />
          <ServersTable
            servers={servers}
            loading={query.isPending}
            error={query.isError && !data ? query.error : null}
            onRetry={() => void query.refetch()}
          />
        </section>
      </div>
    )
  }

  return (
    <>
      <EnergyPageHeader description={t('overview.description')} />
      {body}
    </>
  )
}
