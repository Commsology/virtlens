// The tests write times in the browser's zone (the VM tab's activity, as the standalone page does), so
// they run in one zone, whatever the machine's: the strings they expect are written out for Tokyo.
export default function setZone(): void {
  process.env.TZ = 'Asia/Tokyo';
}
