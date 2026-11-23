# Infus Monitoring Server

## Overview

Infus Monitoring Server is a server-side project for an infusion monitoring system. This repository contains the source code currently available for the project. Development is ongoing, so features and documentation may change as the project evolves.

> [!IMPORTANT]
> This Repo ar part of the task for the final projects

## Current Features

- Real-time infusion status monitoring through the backend server.
- Patient data management and infusion schedule configuration.
- Storage of monitoring data for analysis and tracking purposes.
- Server API that can be used by client applications or monitoring devices.
- Project structure ready to be extended with additional features such as notifications, dashboards, and further integrations.

## Getting Started

### Download the Project

Install Git, then clone the repository:

```bash
git clone https://github.com/CrzxaExe/IoT-Infus-Server.git
cd Iot-Infus-Server
```

Alternatively, download the repository as a ZIP file, extract it, and open a terminal in the extracted project folder.

### Configure Environment Variables

Create a `.env` file by copying the example file:

```bash
cp .env.example .env
```

On Windows PowerShell, use `Copy-Item .env.example .env` instead. Open `.env` and set the values required by your environment. Do not commit the `.env` file, since it may contain sensitive configuration.

### Install Dependencies and Run the Server

Install Go, then open a terminal in the project directory and download the dependencies listed in `go.mod`:

```bash
go mod download
```

Run the server directly from source with:

```bash
go run .
```

Alternatively, build an executable and run it. On Windows PowerShell:

```powershell
go build -o infus-server.exe .
.\infus-server.exe
```

On Linux or macOS:

```bash
go build -o infus-server .
./infus-server
```

These commands assume the server's `main` package is in the project root. If it is in another directory, replace `.` with the path to that package. After startup, check the terminal output for the server address and port.
