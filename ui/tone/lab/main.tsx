import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import 'tailwindcss/preflight.css'
import '../styles/tone.css'
import Home from './Home'

const scheme = matchMedia('(prefers-color-scheme: dark)')
const theme = () => document.documentElement.classList.toggle('dark', scheme.matches)
theme()
scheme.addEventListener('change', theme)

createRoot(document.getElementById('root')!).render(<StrictMode><Home /></StrictMode>)
