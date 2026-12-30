import { usePageTitle } from '../pageTitle'
import { Record } from '../record/Record'
import { PublicLayout } from './PublicLayout'

export default function PublicTrackRecord() {
  usePageTitle('Track record · Forescored')
  return <PublicLayout><Record /></PublicLayout>
}
