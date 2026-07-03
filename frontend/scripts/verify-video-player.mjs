import { readFileSync } from 'node:fs'

const source = readFileSync(new URL('../src/components/VideoPlayer.tsx', import.meta.url), 'utf8')

const checks = [
  {
    name: 'creates a fresh video-js element inside the React effect',
    pass: /document\.createElement\(['"]video-js['"]\)/.test(source) && /\.appendChild\(/.test(source),
  },
  {
    name: 'does not assign the readonly qualityLevels.selectedIndex property',
    pass: !/\b(?:ql|qualityLevels)\.selectedIndex\s=/.test(source),
  },
  {
    name: 'waits for quality levels added after player readiness',
    pass: /addqualitylevel/.test(source),
  },
]

const failures = checks.filter(check => !check.pass)

if (failures.length > 0) {
  console.error('VideoPlayer regression checks failed:')
  for (const failure of failures) {
    console.error(`- ${failure.name}`)
  }
  process.exit(1)
}

console.log('VideoPlayer regression checks passed')
