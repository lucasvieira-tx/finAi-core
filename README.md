
# Título do Projeto

Uma breve descrição sobre o que esse projeto faz e para quem ele é

# 💬 WhatsApp Finance Tracker (Go + MongoDB)

A personal finance tracker that lets you send messages via **WhatsApp** with your **income, expenses, or wages**, then uses **AI** to categorize the transaction and stores it in **MongoDB**. A future dashboard will let you see your balance, categories, and more.

---

## 📌 Features

- 📲 Send financial messages via WhatsApp (e.g., "Spent 50 on lunch")
- 🧠 Automatically categorizes transactions using AI
- 💾 Stores data in MongoDB
- 🔧 REST API for integration with a dashboard
- 🐳 Fully containerized with Docker + Docker Compose
- ⏱️ Future support for job orchestration (Airflow / Temporal)

---

## 🧱 Architecture Overview

[WhatsApp Message] → [Go Backend Server] → [AI Categorizer (OpenAI / local)] → [MongoDB Storage] → [API for Dashboard]

---

## 🚀 Tech Stack

| Layer           | Technology                |
|----------------|---------------------------|
| Language        | Go                        |
| Database        | MongoDB                   |
| API Framework   | Gin                       |
| AI Categorizer  | OpenAI (GPT) or custom    |
| Messaging       | WhatsApp API (Twilio)     |
| Orchestration   | Airflow or Temporal (TBD) |
| Containerization| Docker + Docker Compose   |
| Frontend        | React (future)            |

---

## 🛠️ Getting Started

### 1. Clone the project

```bash
git clone https://github.com/yourusername/go-whatsapp-finance.git
cd go-whatsapp-finance
```

### 2. Create your .env
```bash
cp .env.example .env
```
#### Edit .env:

```bash
MONGO_URI=mongodb://mongo:27017
MONGO_DB=whatsapp_finance
PORT=8080
```

### 3. Start the app with Docker

```bash
docker-compose up --build
```

### 4. Run the tests

```bash
go test ./...
```

### Example API Call

```bash
curl -X POST http://localhost:8080/api/transactions \
-H "Content-Type: application/json" \
-d '{
  "phone": "+5511999999999",
  "amount": 50,
  "type": "expense",
  "category": "food",
  "description": "lunch",
  "created_at": "2025-07-19T14:00:00Z"
}'
```


### 📅 Roadmap
- [ ]  MongoDB integration
- [ ]  Dockerized Go backend
- [ ]  AI-based categorization with OpenAI
- [ ]  Web dashboard with React
- [ ]  WhatsApp integration (WhatsApp Bussines API)
- [ ]  Weekly summary report via WhatsApp
- [ ]  Airflow for scheduling

### 🧠 How AI Categorization Works (coming soon)
#### We'll send incoming messages like:

USER: "I spent 120 on groceries"

To an AI that returns:

```json
{
  "type": "expense",
  "amount": 120,
  "category": "groceries",
  "description": "groceries"
}
```
This will be stored and later visualized in the dashboard.