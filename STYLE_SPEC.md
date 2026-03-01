# Marge App - Style Spec

## Tech Stack
- **Framework**: React + TypeScript + Vite
- **Styling**: Tailwind CSS v4 + shadcn/ui
- **Icons**: Lucide React
- **Components**: Radix UI primitives via shadcn/ui

## Fonts
- **Sans**: Outfit
- **Mono**: JetBrains Mono
- **Serif**: Source Serif 4

## Color Palette (OKLCH)

### Light Mode
| Token | Value | Usage |
|-------|-------|-------|
| `--primary` | `oklch(0.45 0.14 259.75)` | Main brand color (purple-blue) |
| `--primary-foreground` | `oklch(1 0 0)` | Text on primary |
| `--background` | `oklch(1 0 0)` | Page background |
| `--foreground` | `oklch(0.32 0 0)` | Main text |
| `--card` | `oklch(1 0 0)` | Card background |
| `--card-foreground` | `oklch(0.32 0 0)` | Card text |
| `--secondary` | `oklch(0.94 0.03 262.54)` | Secondary backgrounds |
| `--secondary-foreground` | `oklch(0.45 0.03 256.8)` | Secondary text |
| `--muted` | `oklch(0.98 0 247.84)` | Muted backgrounds |
| `--muted-foreground` | `oklch(0.55 0.02 264.36)` | Muted text |
| `--accent` | `oklch(0.95 0.03 236.82)` | Accent/hover backgrounds |
| `--accent-foreground` | `oklch(0.38 0.14 265.52)` | Accent text |
| `--destructive` | `oklch(0.64 0.21 25.33)` | Error/destructive actions |
| `--border` | `oklch(0.93 0.01 264.53)` | Borders |
| `--input` | `oklch(0.93 0.01 264.53)` | Input backgrounds |
| `--ring` | `oklch(0.45 0.14 259.75)` | Focus rings |

### Dark Mode
| Token | Value | Usage |
|-------|-------|-------|
| `--background` | `oklch(0.2 0 0)` | Page background |
| `--foreground` | `oklch(0.92 0 0)` | Main text |
| `--card` | `oklch(0.27 0 0)` | Card background |
| `--card-foreground` | `oklch(0.92 0 0)` | Card text |
| `--secondary` | `oklch(0.27 0 0)` | Secondary backgrounds |
| `--muted` | `oklch(0.27 0 0)` | Muted backgrounds |
| `--muted-foreground` | `oklch(0.72 0 0)` | Muted text |
| `--accent` | `oklch(0.38 0.14 265.52)` | Accent/hover |
| `--accent-foreground` | `oklch(0.88 0.06 254.13)` | Accent text |
| `--border` | `oklch(0.37 0 0)` | Borders |
| `--input` | `oklch(0.37 0 0)` | Input backgrounds |

## Design Tokens

### Border Radius
- **Radius**: `0rem` (square edges - no rounded corners)
- Override: `--radius-sm`, `--radius-md`, `--radius-lg`, `--radius-xl`

### Shadows
- Flat design with subtle drop shadows:
```css
--shadow-xs: 2px 2px 0px 0px hsl(0 0% 0% / 0.05);
--shadow-sm: 2px 2px 0px 0px hsl(0 0% 0% / 0.1);
--shadow: 2px 2px 0px 0px hsl(0 0% 0% / 0.1);
--shadow-md: 2px 2px 0px 0px hsl(0 0% 0% / 0.1), 2px 2px 4px -1px hsl(0 0% 0% / 0.1);
```

## UI Components

### Buttons
- Height: `h-9` (default), `h-8` (sm), `h-10` (lg)
- Padding: `px-4 py-2` (default)
- Variants: `default`, `destructive`, `outline`, `secondary`, `ghost`, `link`
- Border radius: `rounded-md`
- Transitions: `transition-all`

### Cards
- Background: `--card`
- Border: `1px solid var(--border)`
- Padding: `p-6` (default)
- Shadow: `shadow-sm`

### Inputs
- Background: `--input`
- Border: `1px solid var(--input)`
- Border radius: `rounded-md`
- Height: `h-9`
- Focus ring: `ring-2 ring-ring`

### Tables
- Header background: `--muted`
- Row hover: `--accent`
- Border: `1px solid var(--border)`

### Sidebar
- Width: `240px` (expanded)
- Background: `--sidebar`
- Active item: `--sidebar-accent`
- Active text: `--sidebar-accent-foreground`

## Layout
- **Spacing scale**: 0.25rem increments
- **Container max-width**: None (fluid)
- **Grid**: 4-column dashboard, 2-column sections

## Dark Mode
- Toggle via `ThemeProvider` with system/light/dark options
- CSS class `.dark` on `<html>` element
- Storage key: `vite-ui-theme`
