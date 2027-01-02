import { resolve } from 'node:path'
import react from '@vitejs/plugin-react'
import { build, createServer } from 'vite'

const root = import.meta.dirname
const help = 'node ui/tone/lab/cli.mjs [--port 1..65535] | build'
const args = process.argv.slice(2)
if (args[0] === '--help') {
  console.log(help)
  process.exit(0)
}
const building = args.length === 1 && args[0] === 'build'
const port = args.length ? Number(args[1]) : 41868
if (args.length && !building && !(args.length === 2 && args[0] === '--port' &&
  /^\d+$/.test(args[1]) && port > 0 && port <= 65535)) {
  console.error(help)
  process.exit(2)
}

// Keep Vite's root, file access and environment independent of the host workspace.
const config = {
  root,
  configFile: false,
  envDir: false,
  publicDir: false,
  plugins: [react()],
  clearScreen: false,
}
if (building) {
  await build(config)
} else {
  const server = await createServer({
    ...config,
    server: {
      host: '127.0.0.1', port, strictPort: true, cors: false,
      fs: { allow: [
        root,
        resolve(root, '../styles/tone.css'),
        resolve(root, '../../../apps/desktop/assets/kubai-line-icons.json'),
      ] },
    },
  })
  try {
    await server.listen()
    server.printUrls()
  } catch (error) {
    await server.close()
    console.error(error.message)
    process.exitCode = 1
  }
}
