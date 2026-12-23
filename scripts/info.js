// Writes the Windows version resource description for a build: build/windows/info.json with the version and
// brand.json's publisher filled in.
//   node scripts/info.js <brand.json> <info.json> <out> <version>
const fs = require('fs');
const [brand, info, out, version] = process.argv.slice(2);
if (!/^\d+\.\d+\.\d+$/.test(version || '')) { console.error('info: version must be x.y.z, got ' + version); process.exit(1); }
const pub = JSON.parse(fs.readFileSync(brand, 'utf8')).publisher || '';
const text = fs.readFileSync(info, 'utf8');
const filled = text.split('PUBLISHER_PLACEHOLDER').join(JSON.stringify(pub).slice(1, -1)).split('VERSION_PLACEHOLDER').join(version);
JSON.parse(filled); // still valid JSON, whatever the publisher holds
fs.writeFileSync(out, filled);
