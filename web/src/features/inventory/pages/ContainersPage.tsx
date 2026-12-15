import { AssetListPage } from '../components/list/AssetListPage'

/** /containers: containers running on servers and VMs. */
export function ContainersPage() {
  return <AssetListPage kind="container" />
}
