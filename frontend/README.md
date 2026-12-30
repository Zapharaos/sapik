![GitHub License](https://img.shields.io/github/license/Zapharaos/sapik-ui)
![Angular](https://img.shields.io/badge/Angular-19-DD0031?logo=angular&logoColor=white)

**Backend:** [sapik-backend](https://github.com/Zapharaos/sapik-backend)

# Sapik 🌵

**Sapik** ("ça pique") shares travel expenses between friends, Tricount-style, with first-class multi-currency support.

## 🎯 Features

- **Several trips**, each with its participants, categories, a main currency (balances) and a second currency shown next to every amount
- **Expenses** with title, date, time and time zone, payer, categories (several), pictures and notes
- **Splits**: equal, by shares, by percentage or by exact amounts, with a live preview
- **Two amounts per expense**: type one and the other is converted at the rate of the expense's date and time; type both and the rate is derived from them
- **Balances** with suggested reimbursements, recorded in one tap
- **Stats** by category, by day and by person, in either currency
- Mobile-first, installable (PWA), French and English

## 🛠️ Technologies

- **Angular 19** (standalone components, signals)
- **PrimeNG** with a custom Aura preset
- **Tailwind CSS**
- **ngx-translate**

## 🚀 Getting Started

```bash
git clone https://github.com/Zapharaos/sapik-ui.git
cd sapik-ui
npm install
npm start
```

The app runs on `http://localhost:4200` and expects [sapik-backend](https://github.com/Zapharaos/sapik-backend) on `http://localhost:3000` (see `src/environments`).

## 📁 Structure

```
src/app
├── core            # API client and models, locale and currency configuration
├── modules
│   ├── common      # Not found page
│   └── trips       # Trip list, trip tabs (expenses, balances, stats, settings), expense form and detail
└── shared          # Layout, avatar, currency picker, money pipe, date and money helpers
```

## 📄 License

MIT
