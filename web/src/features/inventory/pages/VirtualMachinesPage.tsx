import { AssetListPage } from '../components/list/AssetListPage'

/** /vms: VPS, VDS and other guests of the servers. */
export function VirtualMachinesPage() {
  return <AssetListPage kind="vm" />
}
