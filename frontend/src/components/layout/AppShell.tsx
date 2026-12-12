import { useState } from "react";
import { Link, NavLink, Outlet } from "react-router";
import { HugeiconsIcon } from "@hugeicons/react"
import { Cancel01Icon, Menu01Icon } from "@hugeicons/core-free-icons";
import { Button } from "@/components/ui/button";

const navigationLinks = [
  { to: "/", label: "Run predictions" },
  { to: "/runs", label: "Run history" },
  { to: "/transactions", label: "Transactions"},
  { to: "/models", label: "Models" },
]

const CONTAINER_CLASS =
  "mx-auto w-full max-w-[1440px] px-5 lg:px-16"

export default function AppShell() {
  const [menuOpen, setMenuOpen] = useState(false)

  return (
    <div className="flex min-h-svh flex-col bg-background text-foreground">
      <header className="border-b border-border">
        <div
          className={`${CONTAINER_CLASS} flex min-h-20 items-center justify-between lg:min-h-[78px]`}
        >
          <Link to="/" className="flex flex-col">
            <span className="text-lg font-semibold leading-[26px]">PaySim</span>
            <span className="text-xs leading-[18px] text-muted-foreground">
              FRAUD ANALYTICS
            </span>
          </Link>
          <nav aria-label="Main navigation" className="hidden items-center gap-8 lg:flex">
            {navigationLinks.map(({ to, label }) => (
              <NavLink
                key={to}
                to={to}
                end={to === "/"}
                className={({ isActive }) =>
                  `rounded-md px-5 py-3 text-sm font-medium ${isActive ? "bg-muted" : "hover:bg-muted/60"
                  }`
                }
              >
                {label}
              </NavLink>
            ))}
            <span className="text-xs text-muted-foreground">
              University Project
            </span>
          </nav>
          <Button
            type="button"
            variant="outline"
            className="h-[46px] rounded-md lg:hidden"
            aria-expanded={menuOpen}
            aria-controls="mobile-navigation"
            aria-label={menuOpen ? "Close navigation" : "Open navigation"}
            onClick={() => setMenuOpen((prev) => !prev)}
          >
            Menu
            <HugeiconsIcon
              icon={menuOpen ? Cancel01Icon : Menu01Icon}
              size={18}
              aria-hidden="true"
            />
          </Button>
        </div>

        {menuOpen && (
          <nav
            id="mobile-navigation"
            aria-label="Mobile navigation"
            className={`${CONTAINER_CLASS} flex flex-col gap-1 pb-4 lg:hidden`}
          >
            {navigationLinks.map(({ to, label }) => (
              <NavLink
                key={to}
                to={to}
                end={to === "/"}
                onClick={() => setMenuOpen(false)}
                className={({ isActive }) =>
                  `rounded-md px-4 py-3 text-sm font-medium ${isActive ? "bg-muted" : "hover:bg-muted/60"
                  }`
                }
              >
                {label}
              </NavLink>
            ))}
          </nav>
        )}
      </header>

      <main
        className={`${CONTAINER_CLASS} flex-1 py-7 lg:py-10`}
      >
        <Outlet />
      </main>
      <footer
        className={`${CONTAINER_CLASS} pb-6 text-center text-xs leading-[18px] text-muted-foreground lg:text-left`}
      >
        PaySim synthetic data · For learning purposes only
      </footer>
    </div>
  )
}
