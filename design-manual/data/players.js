// Real player cards: Pitbull, Bigode, Jovi and Gala, plus Koba (no Riot
// account yet) for that state — the JSON of GET /api/players/{id}/card (v2)
// — and Pitbull's "Mais detalhes" (GET /api/players/{id}/details?view=ranked
// and /games?view=ranked), from a copy of the league database, 2026-12-05.
// Generated, never edited by hand (README.md, Player card). A classic script
// that sets globals, so index.html also works from file://.
window.MANUAL_PLAYERS = [
  {
    "status": "ok",
    "player": {
      "id": 13,
      "nickname": "Pitbull",
      "riotId": "pitbull#cat",
      "position": "jungle",
      "team": {
        "id": 3,
        "tag": "GEN",
        "name": "Geralmente é Noob",
        "color": "#b8892f",
        "textColor": "#0c0c0e"
      }
    },
    "queue": "solo",
    "games": 559,
    "rank": {
      "tier": "MASTER",
      "division": "I",
      "lp": 46,
      "wins": 433,
      "losses": 440
    },
    "stats": {
      "kda": 2.08,
      "csPerMin": 6.3,
      "winRate": 49.6
    },
    "mainChampion": {
      "id": "Velkoz",
      "name": "Vel'Koz"
    },
    "overall": {
      "value": null,
      "status": "no_games",
      "position": null,
      "games": 0,
      "peers": 0
    },
    "axes": {
      "benchmark": "2026.1",
      "ranked": {
        "games": 200,
        "position": "jungle",
        "values": {
          "fighting": {
            "score": 61,
            "kind": "league",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "killParticipation",
                "value": 50,
                "unit": "percent",
                "agg": "median",
                "score": 60
              },
              {
                "key": "takedownsPerMin",
                "value": 0.54,
                "unit": "perMin",
                "agg": "median",
                "score": 62
              }
            ]
          },
          "damage": {
            "score": 65,
            "kind": "standard",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "damagePerMin",
                "value": 714.1,
                "unit": "perMin",
                "agg": "median",
                "score": 64
              },
              {
                "key": "damageShare",
                "value": 19.5,
                "unit": "percent",
                "agg": "median",
                "score": 66
              }
            ]
          },
          "survival": {
            "score": 57,
            "kind": "standard",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "deathsPerMin",
                "value": 0.23,
                "unit": "perMin",
                "agg": "median",
                "score": 56
              },
              {
                "key": "deadShare",
                "value": 11.1,
                "unit": "percent",
                "agg": "median",
                "score": 57
              }
            ]
          },
          "farming": {
            "score": 61,
            "kind": "standard",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 6.75,
                "unit": "perMin",
                "agg": "median",
                "score": 60
              },
              {
                "key": "goldPerMin",
                "value": 453.13,
                "unit": "perMin",
                "agg": "median",
                "score": 62
              }
            ]
          },
          "vision": {
            "score": 59,
            "kind": "standard",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "visionPerMin",
                "value": 0.96,
                "unit": "perMin",
                "agg": "median",
                "score": 64
              },
              {
                "key": "controlWardsPerMin",
                "value": 0.03,
                "unit": "perMin",
                "agg": "mean",
                "score": 45
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.12,
                "unit": "perMin",
                "agg": "median",
                "score": 61
              }
            ]
          },
          "earlyGame": {
            "score": 52,
            "kind": "league",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "csAt10",
                "value": 63.48,
                "unit": "count",
                "agg": "median",
                "score": 52
              },
              {
                "key": "maxCsLead",
                "value": 17,
                "unit": "count",
                "agg": "median",
                "score": 56
              },
              {
                "key": "laningLead",
                "value": 6.2,
                "unit": "percent",
                "agg": "mean",
                "score": 47
              }
            ]
          },
          "precision": {
            "score": 70,
            "kind": "league",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsHitPerMin",
                "value": 0.63,
                "unit": "perMin",
                "agg": "median",
                "score": 70
              }
            ]
          },
          "evasion": {
            "score": 61,
            "kind": "league",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsDodgedPerMin",
                "value": 0.74,
                "unit": "perMin",
                "agg": "median",
                "score": 60
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.08,
                "unit": "perMin",
                "agg": "mean",
                "score": 62
              }
            ]
          }
        },
        "missing": {}
      },
      "league": null
    },
    "topChampions": [
      {
        "id": "Velkoz",
        "name": "Vel'Koz",
        "games": 44,
        "winRate": 45.5,
        "kda": 2.22
      },
      {
        "id": "Shyvana",
        "name": "Shyvana",
        "games": 35,
        "winRate": 57.1,
        "kda": 2.51
      },
      {
        "id": "Vayne",
        "name": "Vayne",
        "games": 22,
        "winRate": 45.5,
        "kda": 1.66
      }
    ],
    "highlights": [
      {
        "kind": "champion",
        "champion": {
          "id": "Quinn",
          "name": "Quinn"
        },
        "games": 15,
        "winRate": 66.7
      },
      {
        "kind": "champion",
        "champion": {
          "id": "Fiddlesticks",
          "name": "Fiddlesticks"
        },
        "games": 20,
        "winRate": 65
      },
      {
        "kind": "champion",
        "champion": {
          "id": "Graves",
          "name": "Graves"
        },
        "games": 11,
        "winRate": 63.6
      },
      {
        "kind": "pentakills",
        "count": 3
      }
    ]
  },
  {
    "status": "ok",
    "player": {
      "id": 11,
      "nickname": "Bigode",
      "riotId": "João Bigode#GAREN",
      "position": "top",
      "team": {
        "id": 3,
        "tag": "GEN",
        "name": "Geralmente é Noob",
        "color": "#b8892f",
        "textColor": "#0c0c0e"
      }
    },
    "queue": "solo",
    "games": 329,
    "rank": {
      "tier": "MASTER",
      "division": "I",
      "lp": 66,
      "wins": 316,
      "losses": 299
    },
    "stats": {
      "kda": 2.1,
      "csPerMin": 7.5,
      "winRate": 51.4
    },
    "mainChampion": {
      "id": "Garen",
      "name": "Garen"
    },
    "overall": {
      "value": null,
      "status": "no_games",
      "position": null,
      "games": 0,
      "peers": 0
    },
    "axes": {
      "benchmark": "2026.1",
      "ranked": {
        "games": 305,
        "position": "top",
        "values": {
          "fighting": {
            "score": 54,
            "kind": "league",
            "games": 305,
            "small": false,
            "metrics": [
              {
                "key": "killParticipation",
                "value": 30.9,
                "unit": "percent",
                "agg": "median",
                "score": 54
              },
              {
                "key": "takedownsPerMin",
                "value": 0.33,
                "unit": "perMin",
                "agg": "median",
                "score": 54
              }
            ]
          },
          "damage": {
            "score": 56,
            "kind": "standard",
            "games": 305,
            "small": false,
            "metrics": [
              {
                "key": "damagePerMin",
                "value": 720.44,
                "unit": "perMin",
                "agg": "median",
                "score": 54
              },
              {
                "key": "damageShare",
                "value": 20.6,
                "unit": "percent",
                "agg": "median",
                "score": 57
              }
            ]
          },
          "survival": {
            "score": 83,
            "kind": "standard",
            "games": 305,
            "small": false,
            "metrics": [
              {
                "key": "deathsPerMin",
                "value": 0.16,
                "unit": "perMin",
                "agg": "median",
                "score": 83
              },
              {
                "key": "deadShare",
                "value": 8.7,
                "unit": "percent",
                "agg": "median",
                "score": 82
              }
            ]
          },
          "farming": {
            "score": 65,
            "kind": "standard",
            "games": 305,
            "small": false,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 7.81,
                "unit": "perMin",
                "agg": "median",
                "score": 68
              },
              {
                "key": "goldPerMin",
                "value": 406.24,
                "unit": "perMin",
                "agg": "median",
                "score": 59
              }
            ]
          },
          "vision": {
            "score": 53,
            "kind": "standard",
            "games": 305,
            "small": false,
            "metrics": [
              {
                "key": "visionPerMin",
                "value": 0.77,
                "unit": "perMin",
                "agg": "median",
                "score": 60
              },
              {
                "key": "controlWardsPerMin",
                "value": 0,
                "unit": "perMin",
                "agg": "mean",
                "score": 30
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.04,
                "unit": "perMin",
                "agg": "median",
                "score": 62
              }
            ]
          },
          "earlyGame": {
            "score": 60,
            "kind": "league",
            "games": 305,
            "small": false,
            "metrics": [
              {
                "key": "csAt10",
                "value": 75,
                "unit": "count",
                "agg": "median",
                "score": 69
              },
              {
                "key": "maxCsLead",
                "value": 18.5,
                "unit": "count",
                "agg": "median",
                "score": 56
              },
              {
                "key": "laningLead",
                "value": 15.5,
                "unit": "percent",
                "agg": "mean",
                "score": 55
              }
            ]
          },
          "precision": null,
          "evasion": {
            "score": 63,
            "kind": "league",
            "games": 305,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsDodgedPerMin",
                "value": 0.65,
                "unit": "perMin",
                "agg": "median",
                "score": 62
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.08,
                "unit": "perMin",
                "agg": "mean",
                "score": 64
              }
            ]
          }
        },
        "missing": {
          "precision": "few_skillshots"
        }
      },
      "league": null
    },
    "topChampions": [
      {
        "id": "Garen",
        "name": "Garen",
        "games": 72,
        "winRate": 61.1,
        "kda": 2.55
      },
      {
        "id": "XinZhao",
        "name": "Xin Zhao",
        "games": 62,
        "winRate": 50,
        "kda": 1.84
      },
      {
        "id": "Udyr",
        "name": "Udyr",
        "games": 55,
        "winRate": 45.5,
        "kda": 1.68
      }
    ],
    "highlights": [
      {
        "kind": "axis",
        "view": "ranked",
        "axis": "survival",
        "value": 83
      },
      {
        "kind": "champion",
        "champion": {
          "id": "Malphite",
          "name": "Malphite"
        },
        "games": 17,
        "winRate": 64.7
      },
      {
        "kind": "champion",
        "champion": {
          "id": "MonkeyKing",
          "name": "Wukong"
        },
        "games": 17,
        "winRate": 64.7
      },
      {
        "kind": "champion",
        "champion": {
          "id": "Garen",
          "name": "Garen"
        },
        "games": 72,
        "winRate": 61.1
      }
    ]
  },
  {
    "status": "ok",
    "player": {
      "id": 14,
      "nickname": "Jovi",
      "riotId": "jovi#peep",
      "position": "bot",
      "team": {
        "id": 3,
        "tag": "GEN",
        "name": "Geralmente é Noob",
        "color": "#b8892f",
        "textColor": "#0c0c0e"
      }
    },
    "queue": "solo",
    "games": 472,
    "rank": {
      "tier": "EMERALD",
      "division": "IV",
      "lp": 34,
      "wins": 451,
      "losses": 435
    },
    "stats": {
      "kda": 2.27,
      "csPerMin": 6.5,
      "winRate": 50.9
    },
    "mainChampion": {
      "id": "Sivir",
      "name": "Sivir"
    },
    "overall": {
      "value": null,
      "status": "no_games",
      "position": null,
      "games": 0,
      "peers": 0
    },
    "axes": {
      "benchmark": "2026.1",
      "ranked": {
        "games": 245,
        "position": "bot",
        "values": {
          "fighting": {
            "score": 66,
            "kind": "league",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "killParticipation",
                "value": 51,
                "unit": "percent",
                "agg": "median",
                "score": 65
              },
              {
                "key": "takedownsPerMin",
                "value": 0.56,
                "unit": "perMin",
                "agg": "median",
                "score": 67
              }
            ]
          },
          "damage": {
            "score": 66,
            "kind": "standard",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "damagePerMin",
                "value": 884.57,
                "unit": "perMin",
                "agg": "median",
                "score": 63
              },
              {
                "key": "damageShare",
                "value": 24.7,
                "unit": "percent",
                "agg": "median",
                "score": 67
              }
            ]
          },
          "survival": {
            "score": 54,
            "kind": "standard",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "deathsPerMin",
                "value": 0.26,
                "unit": "perMin",
                "agg": "median",
                "score": 53
              },
              {
                "key": "deadShare",
                "value": 11.6,
                "unit": "percent",
                "agg": "median",
                "score": 55
              }
            ]
          },
          "farming": {
            "score": 53,
            "kind": "standard",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 6.98,
                "unit": "perMin",
                "agg": "median",
                "score": 50
              },
              {
                "key": "goldPerMin",
                "value": 476.95,
                "unit": "perMin",
                "agg": "median",
                "score": 59
              }
            ]
          },
          "vision": {
            "score": 44,
            "kind": "standard",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "visionPerMin",
                "value": 0.47,
                "unit": "perMin",
                "agg": "median",
                "score": 42
              },
              {
                "key": "controlWardsPerMin",
                "value": 0,
                "unit": "perMin",
                "agg": "mean",
                "score": 30
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.08,
                "unit": "perMin",
                "agg": "median",
                "score": 61
              }
            ]
          },
          "earlyGame": {
            "score": 55,
            "kind": "league",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "csAt10",
                "value": 59,
                "unit": "count",
                "agg": "median",
                "score": 52
              },
              {
                "key": "maxCsLead",
                "value": 18.5,
                "unit": "count",
                "agg": "median",
                "score": 58
              },
              {
                "key": "laningLead",
                "value": 10.4,
                "unit": "percent",
                "agg": "mean",
                "score": 56
              }
            ]
          },
          "precision": {
            "score": 61,
            "kind": "league",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsHitPerMin",
                "value": 1.18,
                "unit": "perMin",
                "agg": "median",
                "score": 61
              }
            ]
          },
          "evasion": {
            "score": 67,
            "kind": "league",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsDodgedPerMin",
                "value": 0.94,
                "unit": "perMin",
                "agg": "median",
                "score": 62
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.11,
                "unit": "perMin",
                "agg": "mean",
                "score": 71
              }
            ]
          }
        },
        "missing": {}
      },
      "league": null
    },
    "topChampions": [
      {
        "id": "Sivir",
        "name": "Sivir",
        "games": 28,
        "winRate": 53.6,
        "kda": 2.25
      },
      {
        "id": "MissFortune",
        "name": "Miss Fortune",
        "games": 27,
        "winRate": 55.6,
        "kda": 2.75
      },
      {
        "id": "Jinx",
        "name": "Jinx",
        "games": 26,
        "winRate": 61.5,
        "kda": 2.21
      }
    ],
    "highlights": [
      {
        "kind": "champion",
        "champion": {
          "id": "Varus",
          "name": "Varus"
        },
        "games": 11,
        "winRate": 72.7
      },
      {
        "kind": "champion",
        "champion": {
          "id": "Jinx",
          "name": "Jinx"
        },
        "games": 26,
        "winRate": 61.5
      },
      {
        "kind": "pentakills",
        "count": 1
      }
    ]
  },
  {
    "status": "ok",
    "player": {
      "id": 4,
      "nickname": "Gala",
      "riotId": "gala#zone",
      "position": "bot",
      "team": {
        "id": 1,
        "tag": "JDG",
        "name": "Já Deu Gala",
        "color": "#e86b8f",
        "textColor": "#0c0c0e"
      }
    },
    "queue": "flex",
    "games": 42,
    "rank": {
      "tier": "MASTER",
      "division": "I",
      "lp": 0,
      "wins": 57,
      "losses": 53
    },
    "stats": {
      "kda": 2.36,
      "csPerMin": 7.4,
      "winRate": 51.8
    },
    "mainChampion": {
      "id": "Kaisa",
      "name": "Kai'Sa"
    },
    "overall": {
      "value": null,
      "status": "no_games",
      "position": null,
      "games": 0,
      "peers": 0
    },
    "axes": {
      "benchmark": "2026.1",
      "ranked": {
        "games": 27,
        "position": "bot",
        "values": {
          "fighting": {
            "score": 86,
            "kind": "league",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "killParticipation",
                "value": 61.3,
                "unit": "percent",
                "agg": "median",
                "score": 81
              },
              {
                "key": "takedownsPerMin",
                "value": 0.77,
                "unit": "perMin",
                "agg": "median",
                "score": 95
              }
            ]
          },
          "damage": {
            "score": 94,
            "kind": "standard",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "damagePerMin",
                "value": 1211.39,
                "unit": "perMin",
                "agg": "median",
                "score": 99
              },
              {
                "key": "damageShare",
                "value": 30.9,
                "unit": "percent",
                "agg": "median",
                "score": 92
              }
            ]
          },
          "survival": {
            "score": 52,
            "kind": "standard",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "deathsPerMin",
                "value": 0.27,
                "unit": "perMin",
                "agg": "median",
                "score": 54
              },
              {
                "key": "deadShare",
                "value": 13.4,
                "unit": "percent",
                "agg": "median",
                "score": 50
              }
            ]
          },
          "farming": {
            "score": 78,
            "kind": "standard",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 8.23,
                "unit": "perMin",
                "agg": "median",
                "score": 68
              },
              {
                "key": "goldPerMin",
                "value": 589.49,
                "unit": "perMin",
                "agg": "median",
                "score": 99
              }
            ]
          },
          "vision": {
            "score": 54,
            "kind": "standard",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "visionPerMin",
                "value": 0.61,
                "unit": "perMin",
                "agg": "median",
                "score": 59
              },
              {
                "key": "controlWardsPerMin",
                "value": 0,
                "unit": "perMin",
                "agg": "mean",
                "score": 32
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.13,
                "unit": "perMin",
                "agg": "median",
                "score": 66
              }
            ]
          },
          "earlyGame": {
            "score": 78,
            "kind": "league",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "csAt10",
                "value": 67,
                "unit": "count",
                "agg": "median",
                "score": 64
              },
              {
                "key": "maxCsLead",
                "value": 53,
                "unit": "count",
                "agg": "median",
                "score": 99
              },
              {
                "key": "laningLead",
                "value": 22.2,
                "unit": "percent",
                "agg": "mean",
                "score": 70
              }
            ]
          },
          "precision": {
            "score": 49,
            "kind": "league",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "skillshotsHitPerMin",
                "value": 0.77,
                "unit": "perMin",
                "agg": "median",
                "score": 49
              }
            ]
          },
          "evasion": {
            "score": 69,
            "kind": "league",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "skillshotsDodgedPerMin",
                "value": 0.94,
                "unit": "perMin",
                "agg": "median",
                "score": 62
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.13,
                "unit": "perMin",
                "agg": "mean",
                "score": 75
              }
            ]
          }
        },
        "missing": {}
      },
      "league": null
    },
    "topChampions": [
      {
        "id": "Kaisa",
        "name": "Kai'Sa",
        "games": 11,
        "winRate": 63.6,
        "kda": 3.25
      },
      {
        "id": "Kalista",
        "name": "Kalista",
        "games": 4,
        "winRate": 50,
        "kda": 2.17
      },
      {
        "id": "Zeri",
        "name": "Zeri",
        "games": 3,
        "winRate": 66.7,
        "kda": 2.92
      }
    ],
    "highlights": [
      {
        "kind": "axis",
        "view": "ranked",
        "axis": "damage",
        "value": 94
      },
      {
        "kind": "axis",
        "view": "ranked",
        "axis": "fighting",
        "value": 86
      },
      {
        "kind": "champion",
        "champion": {
          "id": "Kaisa",
          "name": "Kai'Sa"
        },
        "games": 11,
        "winRate": 63.6
      },
      {
        "kind": "pentakills",
        "count": 2
      }
    ]
  },
  {
    "status": "no_riot_account",
    "player": {
      "id": 12,
      "nickname": "Koba",
      "riotId": null,
      "position": null,
      "team": {
        "id": 3,
        "tag": "GEN",
        "name": "Geralmente é Noob",
        "color": "#b8892f",
        "textColor": "#0c0c0e"
      }
    },
    "queue": null,
    "games": 0,
    "rank": null,
    "stats": {
      "kda": null,
      "csPerMin": null,
      "winRate": null
    },
    "mainChampion": null,
    "overall": {
      "value": null,
      "status": "no_games",
      "position": null,
      "games": 0,
      "peers": 0
    },
    "axes": {
      "benchmark": "2026.1",
      "ranked": null,
      "league": null
    },
    "topChampions": [],
    "highlights": []
  }
];
window.MANUAL_DETAILS = {
  "details": {
    "view": "ranked",
    "status": "ok",
    "queue": "solo",
    "position": "jungle",
    "games": 200,
    "benchmark": "2026.1",
    "groups": [
      {
        "key": "combat",
        "stats": [
          {
            "key": "kills",
            "agg": "median",
            "unit": "count",
            "value": 7,
            "perGame": null,
            "games": 200,
            "reference": 7,
            "axis": null
          },
          {
            "key": "deaths",
            "agg": "median",
            "unit": "count",
            "value": 6,
            "perGame": null,
            "games": 200,
            "reference": 6,
            "axis": null
          },
          {
            "key": "assists",
            "agg": "median",
            "unit": "count",
            "value": 7,
            "perGame": null,
            "games": 200,
            "reference": 7,
            "axis": null
          },
          {
            "key": "kda",
            "agg": "ratio",
            "unit": "ratio",
            "value": 2.38,
            "perGame": null,
            "games": 200,
            "reference": 2.64,
            "axis": null
          },
          {
            "key": "killParticipation",
            "agg": "median",
            "unit": "percent",
            "value": 50,
            "perGame": null,
            "games": 200,
            "reference": 50,
            "axis": "fighting"
          },
          {
            "key": "takedownsPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.54,
            "perGame": null,
            "games": 200,
            "reference": 0.53,
            "axis": "fighting"
          },
          {
            "key": "doubleKills",
            "agg": "total",
            "unit": "count",
            "value": 128,
            "perGame": 0.64,
            "games": 200,
            "reference": 0.821,
            "axis": null
          },
          {
            "key": "tripleKills",
            "agg": "total",
            "unit": "count",
            "value": 20,
            "perGame": 0.1,
            "games": 200,
            "reference": 0.114,
            "axis": null
          },
          {
            "key": "quadraKills",
            "agg": "total",
            "unit": "count",
            "value": 7,
            "perGame": 0.035,
            "games": 200,
            "reference": 0.012,
            "axis": null
          },
          {
            "key": "pentaKills",
            "agg": "total",
            "unit": "count",
            "value": 2,
            "perGame": 0.01,
            "games": 200,
            "reference": 0.002,
            "axis": null
          },
          {
            "key": "firstBlood",
            "agg": "rate",
            "unit": "percent",
            "value": 20,
            "perGame": null,
            "games": 200,
            "reference": 12,
            "axis": null
          },
          {
            "key": "soloKills",
            "agg": "mean",
            "unit": "count",
            "value": 1.38,
            "perGame": null,
            "games": 200,
            "reference": 1.4,
            "axis": null
          },
          {
            "key": "outnumberedKills",
            "agg": "mean",
            "unit": "count",
            "value": 1.27,
            "perGame": null,
            "games": 200,
            "reference": 1.47,
            "axis": null
          },
          {
            "key": "pickKillsWithAlly",
            "agg": "median",
            "unit": "count",
            "value": 12,
            "perGame": null,
            "games": 200,
            "reference": 12,
            "axis": null
          },
          {
            "key": "immobilizeAndKill",
            "agg": "median",
            "unit": "count",
            "value": 3,
            "perGame": null,
            "games": 200,
            "reference": 4,
            "axis": null
          },
          {
            "key": "killsNearEnemyTurret",
            "agg": "mean",
            "unit": "count",
            "value": 1.68,
            "perGame": null,
            "games": 200,
            "reference": 1.58,
            "axis": null
          },
          {
            "key": "killsUnderOwnTurret",
            "agg": "mean",
            "unit": "count",
            "value": 0.72,
            "perGame": null,
            "games": 200,
            "reference": 0.68,
            "axis": null
          },
          {
            "key": "aces",
            "agg": "total",
            "unit": "count",
            "value": 141,
            "perGame": 0.705,
            "games": 200,
            "reference": 0.705,
            "axis": null
          },
          {
            "key": "perfectGames",
            "agg": "total",
            "unit": "count",
            "value": 0,
            "perGame": 0,
            "games": 200,
            "reference": 0.001,
            "axis": null
          },
          {
            "key": "ccPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.71,
            "perGame": null,
            "games": 200,
            "reference": 0.72,
            "axis": null
          },
          {
            "key": "immobilizationsPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.37,
            "perGame": null,
            "games": 200,
            "reference": 0.47,
            "axis": null
          },
          {
            "key": "skillshotsHitPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.63,
            "perGame": null,
            "games": 200,
            "reference": 0.44,
            "axis": "precision"
          },
          {
            "key": "earlySkillshotsHit",
            "agg": "median",
            "unit": "count",
            "value": 2,
            "perGame": null,
            "games": 200,
            "reference": null,
            "axis": null
          },
          {
            "key": "skillshotsDodgedPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.74,
            "perGame": null,
            "games": 200,
            "reference": 0.75,
            "axis": "evasion"
          },
          {
            "key": "quickDodgesPerMin",
            "agg": "mean",
            "unit": "perMin",
            "value": 0.08,
            "perGame": null,
            "games": 200,
            "reference": 0.08,
            "axis": "evasion"
          },
          {
            "key": "castsQ",
            "agg": "median",
            "unit": "perMin",
            "value": 5.14,
            "perGame": null,
            "games": 200,
            "reference": null,
            "axis": null
          },
          {
            "key": "castsW",
            "agg": "median",
            "unit": "perMin",
            "value": 3.12,
            "perGame": null,
            "games": 200,
            "reference": null,
            "axis": null
          },
          {
            "key": "castsE",
            "agg": "median",
            "unit": "perMin",
            "value": 3.01,
            "perGame": null,
            "games": 200,
            "reference": null,
            "axis": null
          },
          {
            "key": "castsR",
            "agg": "median",
            "unit": "perMin",
            "value": 0.38,
            "perGame": null,
            "games": 200,
            "reference": null,
            "axis": null
          },
          {
            "key": "summonerCasts",
            "agg": "median",
            "unit": "count",
            "value": 20,
            "perGame": null,
            "games": 200,
            "reference": null,
            "axis": null
          }
        ]
      },
      {
        "key": "damage",
        "stats": [
          {
            "key": "damage",
            "agg": "median",
            "unit": "count",
            "value": 20756.5,
            "perGame": null,
            "games": 200,
            "reference": 19780,
            "axis": null
          },
          {
            "key": "damagePerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 714.1,
            "perGame": null,
            "games": 200,
            "reference": 685.8,
            "axis": "damage"
          },
          {
            "key": "damageShare",
            "agg": "median",
            "unit": "percent",
            "value": 19.5,
            "perGame": null,
            "games": 200,
            "reference": 18.6,
            "axis": "damage"
          },
          {
            "key": "physicalShare",
            "agg": "ratio",
            "unit": "percent",
            "value": 58.1,
            "perGame": null,
            "games": 200,
            "reference": 61.4,
            "axis": null
          },
          {
            "key": "magicShare",
            "agg": "ratio",
            "unit": "percent",
            "value": 28.9,
            "perGame": null,
            "games": 200,
            "reference": 28.9,
            "axis": null
          },
          {
            "key": "trueShare",
            "agg": "ratio",
            "unit": "percent",
            "value": 13,
            "perGame": null,
            "games": 200,
            "reference": 9.7,
            "axis": null
          },
          {
            "key": "buildingDamagePerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 92.28,
            "perGame": null,
            "games": 200,
            "reference": 43.32,
            "axis": null
          },
          {
            "key": "epicMonsterDamagePerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 748.68,
            "perGame": null,
            "games": 200,
            "reference": 792.5,
            "axis": null
          }
        ]
      },
      {
        "key": "survival",
        "stats": [
          {
            "key": "deathsPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.23,
            "perGame": null,
            "games": 200,
            "reference": 0.21,
            "axis": "survival"
          },
          {
            "key": "deadShare",
            "agg": "median",
            "unit": "percent",
            "value": 11.1,
            "perGame": null,
            "games": 200,
            "reference": 10.4,
            "axis": "survival"
          },
          {
            "key": "damageTakenPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 998.5,
            "perGame": null,
            "games": 200,
            "reference": 1056,
            "axis": null
          },
          {
            "key": "mitigatedPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 695.8,
            "perGame": null,
            "games": 200,
            "reference": 798.1,
            "axis": null
          },
          {
            "key": "damageTakenShare",
            "agg": "median",
            "unit": "percent",
            "value": 22.4,
            "perGame": null,
            "games": 200,
            "reference": 23.1,
            "axis": null
          },
          {
            "key": "healPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 400.15,
            "perGame": null,
            "games": 200,
            "reference": 426.4,
            "axis": null
          },
          {
            "key": "timeDead",
            "agg": "median",
            "unit": "seconds",
            "value": 183.5,
            "perGame": null,
            "games": 200,
            "reference": 176,
            "axis": null
          },
          {
            "key": "longestAlive",
            "agg": "median",
            "unit": "seconds",
            "value": 499.5,
            "perGame": null,
            "games": 200,
            "reference": 519,
            "axis": null
          },
          {
            "key": "lowHpSurvivals",
            "agg": "total",
            "unit": "count",
            "value": 14,
            "perGame": 0.07,
            "games": 200,
            "reference": 0.045,
            "axis": null
          },
          {
            "key": "ccSurvivals",
            "agg": "total",
            "unit": "count",
            "value": 434,
            "perGame": 2.17,
            "games": 200,
            "reference": 2.115,
            "axis": null
          },
          {
            "key": "bigHitSurvivals",
            "agg": "total",
            "unit": "count",
            "value": 12,
            "perGame": 0.06,
            "games": 200,
            "reference": 0.08,
            "axis": null
          }
        ]
      },
      {
        "key": "team",
        "stats": [
          {
            "key": "allyHealPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0,
            "perGame": null,
            "games": 200,
            "reference": 0,
            "axis": null
          },
          {
            "key": "allyShieldPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0,
            "perGame": null,
            "games": 200,
            "reference": 0,
            "axis": null
          },
          {
            "key": "saves",
            "agg": "total",
            "unit": "count",
            "value": 1,
            "perGame": 0.005,
            "games": 200,
            "reference": 0.029,
            "axis": null
          }
        ]
      },
      {
        "key": "farm",
        "stats": [
          {
            "key": "csPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 6.75,
            "perGame": null,
            "games": 200,
            "reference": 6.72,
            "axis": "farming"
          },
          {
            "key": "laneCsPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 1.21,
            "perGame": null,
            "games": 200,
            "reference": 0.9,
            "axis": null
          },
          {
            "key": "jungleCsPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 5.57,
            "perGame": null,
            "games": 200,
            "reference": 5.73,
            "axis": null
          },
          {
            "key": "gold",
            "agg": "median",
            "unit": "count",
            "value": 12857,
            "perGame": null,
            "games": 200,
            "reference": 13100,
            "axis": null
          },
          {
            "key": "goldPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 453.13,
            "perGame": null,
            "games": 200,
            "reference": 451,
            "axis": "farming"
          },
          {
            "key": "bountyGold",
            "agg": "mean",
            "unit": "count",
            "value": 272.21,
            "perGame": null,
            "games": 200,
            "reference": 244.7,
            "axis": null
          },
          {
            "key": "enemyJungleCs",
            "agg": "median",
            "unit": "count",
            "value": 20,
            "perGame": null,
            "games": 200,
            "reference": 12,
            "axis": null
          },
          {
            "key": "buffsStolen",
            "agg": "total",
            "unit": "count",
            "value": 334,
            "perGame": 1.67,
            "games": 200,
            "reference": 1.091,
            "axis": null
          },
          {
            "key": "scuttles",
            "agg": "median",
            "unit": "count",
            "value": 3,
            "perGame": null,
            "games": 200,
            "reference": 3,
            "axis": null
          }
        ]
      },
      {
        "key": "vision",
        "stats": [
          {
            "key": "visionScore",
            "agg": "median",
            "unit": "count",
            "value": 26,
            "perGame": null,
            "games": 200,
            "reference": 25,
            "axis": null
          },
          {
            "key": "visionPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.96,
            "perGame": null,
            "games": 200,
            "reference": 0.87,
            "axis": "vision"
          },
          {
            "key": "wardsPlacedPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.12,
            "perGame": null,
            "games": 200,
            "reference": 0.16,
            "axis": null
          },
          {
            "key": "controlWardsBought",
            "agg": "mean",
            "unit": "count",
            "value": 0.84,
            "perGame": null,
            "games": 200,
            "reference": 1.83,
            "axis": null
          },
          {
            "key": "controlWardsPlaced",
            "agg": "mean",
            "unit": "count",
            "value": 0.78,
            "perGame": null,
            "games": 200,
            "reference": 1.57,
            "axis": null
          },
          {
            "key": "wardsKilledPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 0.12,
            "perGame": null,
            "games": 200,
            "reference": 0.11,
            "axis": "vision"
          },
          {
            "key": "visionVsLaneOpponent",
            "agg": "median",
            "unit": "percent",
            "value": 3.9,
            "perGame": null,
            "games": 197,
            "reference": -0.3,
            "axis": null
          }
        ]
      },
      {
        "key": "objectives",
        "stats": [
          {
            "key": "turretTakedowns",
            "agg": "median",
            "unit": "count",
            "value": 1,
            "perGame": null,
            "games": 200,
            "reference": 1,
            "axis": null
          },
          {
            "key": "plates",
            "agg": "median",
            "unit": "count",
            "value": 5,
            "perGame": null,
            "games": 200,
            "reference": 3,
            "axis": null
          },
          {
            "key": "firstTower",
            "agg": "rate",
            "unit": "percent",
            "value": 14,
            "perGame": null,
            "games": 200,
            "reference": 4,
            "axis": null
          },
          {
            "key": "inhibitorTakedowns",
            "agg": "mean",
            "unit": "count",
            "value": 0.42,
            "perGame": null,
            "games": 200,
            "reference": 0.4,
            "axis": null
          },
          {
            "key": "nexusTakedowns",
            "agg": "total",
            "unit": "count",
            "value": 44,
            "perGame": 0.22,
            "games": 200,
            "reference": 0.258,
            "axis": null
          },
          {
            "key": "dragonTakedowns",
            "agg": "median",
            "unit": "count",
            "value": 2,
            "perGame": null,
            "games": 200,
            "reference": 2,
            "axis": null
          },
          {
            "key": "dragonSoul",
            "agg": "rate",
            "unit": "percent",
            "value": 10,
            "perGame": null,
            "games": 200,
            "reference": 14.6,
            "axis": null
          },
          {
            "key": "elders",
            "agg": "total",
            "unit": "count",
            "value": 3,
            "perGame": 0.015,
            "games": 200,
            "reference": 0.031,
            "axis": null
          },
          {
            "key": "baronTakedowns",
            "agg": "mean",
            "unit": "count",
            "value": 0.46,
            "perGame": null,
            "games": 200,
            "reference": 0.5,
            "axis": null
          },
          {
            "key": "heraldTakedowns",
            "agg": "mean",
            "unit": "count",
            "value": 0.36,
            "perGame": null,
            "games": 200,
            "reference": 0.4,
            "axis": null
          },
          {
            "key": "voidgrubs",
            "agg": "median",
            "unit": "count",
            "value": 2,
            "perGame": null,
            "games": 200,
            "reference": 3,
            "axis": null
          },
          {
            "key": "turretShare",
            "agg": "mean",
            "unit": "percent",
            "value": 27.3,
            "perGame": null,
            "games": 182,
            "reference": 20.4,
            "axis": null
          },
          {
            "key": "epicShare",
            "agg": "mean",
            "unit": "percent",
            "value": 92.3,
            "perGame": null,
            "games": 166,
            "reference": 95.7,
            "axis": null
          },
          {
            "key": "steals",
            "agg": "total",
            "unit": "count",
            "value": 11,
            "perGame": 0.055,
            "games": 200,
            "reference": 0.073,
            "axis": null
          }
        ]
      },
      {
        "key": "early",
        "stats": [
          {
            "key": "csAt10",
            "agg": "median",
            "unit": "count",
            "value": 63.48,
            "perGame": null,
            "games": 200,
            "reference": 67.5,
            "axis": "earlyGame"
          },
          {
            "key": "maxCsLead",
            "agg": "median",
            "unit": "count",
            "value": 17,
            "perGame": null,
            "games": 197,
            "reference": 19.25,
            "axis": "earlyGame"
          },
          {
            "key": "aheadAfterLaning",
            "agg": "rate",
            "unit": "percent",
            "value": 6.2,
            "perGame": null,
            "games": 193,
            "reference": 11.1,
            "axis": "earlyGame"
          },
          {
            "key": "maxLevelLead",
            "agg": "median",
            "unit": "count",
            "value": 1,
            "perGame": null,
            "games": 197,
            "reference": 1,
            "axis": null
          },
          {
            "key": "aheadEarlyLaning",
            "agg": "rate",
            "unit": "percent",
            "value": 4.6,
            "perGame": null,
            "games": 197,
            "reference": 7,
            "axis": null
          },
          {
            "key": "levelOneTakedowns",
            "agg": "total",
            "unit": "count",
            "value": 14,
            "perGame": 0.07,
            "games": 200,
            "reference": 0.053,
            "axis": null
          },
          {
            "key": "gankKills",
            "agg": "mean",
            "unit": "count",
            "value": 1.33,
            "perGame": null,
            "games": 200,
            "reference": 1.33,
            "axis": null
          }
        ]
      }
    ],
    "timeline": null
  },
  "games": [
    {
      "matchId": "BR1_3310467587",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-03T21:27:59Z",
      "duration": 1814,
      "position": "mid",
      "champion": {
        "id": "Viego",
        "name": "Viego"
      },
      "win": false,
      "kills": 3,
      "deaths": 7,
      "assists": 8,
      "cs": 211,
      "gold": 11610,
      "damage": 17571,
      "visionScore": 38,
      "killParticipation": 39.3,
      "damageShare": 18.3,
      "csAt10": 77,
      "timeline": null
    },
    {
      "matchId": "BR1_3310192592",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-02T23:21:58Z",
      "duration": 1964,
      "position": "mid",
      "champion": {
        "id": "Vayne",
        "name": "Vayne"
      },
      "win": false,
      "kills": 1,
      "deaths": 12,
      "assists": 2,
      "cs": 238,
      "gold": 11576,
      "damage": 21335,
      "visionScore": 20,
      "killParticipation": 11.5,
      "damageShare": 16.2,
      "csAt10": 73,
      "timeline": null
    },
    {
      "matchId": "BR1_3309944922",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-02T01:44:02Z",
      "duration": 1800,
      "position": "support",
      "champion": {
        "id": "Seraphine",
        "name": "Seraphine"
      },
      "win": true,
      "kills": 3,
      "deaths": 5,
      "assists": 28,
      "cs": 55,
      "gold": 10139,
      "damage": 19382,
      "visionScore": 116,
      "killParticipation": 63.3,
      "damageShare": 14.4,
      "csAt10": 20,
      "timeline": null
    },
    {
      "matchId": "BR1_3309617231",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-01T00:13:41Z",
      "duration": 1934,
      "position": "mid",
      "champion": {
        "id": "Ekko",
        "name": "Ekko"
      },
      "win": false,
      "kills": 8,
      "deaths": 10,
      "assists": 5,
      "cs": 209,
      "gold": 14020,
      "damage": 26994,
      "visionScore": 34,
      "killParticipation": 50,
      "damageShare": 27.5,
      "csAt10": 71,
      "timeline": null
    },
    {
      "matchId": "BR1_3309606093",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-11-30T23:51:22Z",
      "duration": 915,
      "position": "mid",
      "champion": {
        "id": "Vladimir",
        "name": "Vladimir"
      },
      "win": false,
      "kills": 2,
      "deaths": 4,
      "assists": 1,
      "cs": 104,
      "gold": 5304,
      "damage": 8152,
      "visionScore": 6,
      "killParticipation": 50,
      "damageShare": 24.7,
      "csAt10": 72,
      "timeline": null
    },
    {
      "matchId": "BR1_3309594042",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-11-30T23:18:16Z",
      "duration": 1714,
      "position": "mid",
      "champion": {
        "id": "Annie",
        "name": "Annie"
      },
      "win": false,
      "kills": 7,
      "deaths": 7,
      "assists": 7,
      "cs": 165,
      "gold": 11226,
      "damage": 40339,
      "visionScore": 34,
      "killParticipation": 60.9,
      "damageShare": 31.9,
      "csAt10": 60,
      "timeline": null
    },
    {
      "matchId": "BR1_3309579607",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-11-30T22:52:30Z",
      "duration": 934,
      "position": "mid",
      "champion": {
        "id": "Fizz",
        "name": "Fizz"
      },
      "win": false,
      "kills": 7,
      "deaths": 6,
      "assists": 2,
      "cs": 74,
      "gold": 6535,
      "damage": 10581,
      "visionScore": 8,
      "killParticipation": 40.9,
      "damageShare": 24.5,
      "csAt10": 48,
      "timeline": null
    },
    {
      "matchId": "BR1_3309557950",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-11-30T22:12:10Z",
      "duration": 1734,
      "position": "mid",
      "champion": {
        "id": "Diana",
        "name": "Diana"
      },
      "win": false,
      "kills": 3,
      "deaths": 14,
      "assists": 5,
      "cs": 151,
      "gold": 8864,
      "damage": 26239,
      "visionScore": 22,
      "killParticipation": 21.6,
      "damageShare": 22.5,
      "csAt10": 76,
      "timeline": null
    },
    {
      "matchId": "BR1_3309551693",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-11-30T21:43:40Z",
      "duration": 1436,
      "position": "mid",
      "champion": {
        "id": "Swain",
        "name": "Swain"
      },
      "win": false,
      "kills": 12,
      "deaths": 7,
      "assists": 12,
      "cs": 141,
      "gold": 10742,
      "damage": 41149,
      "visionScore": 18,
      "killParticipation": 70.6,
      "damageShare": 39.2,
      "csAt10": 71,
      "timeline": null
    },
    {
      "matchId": "BR1_3309447666",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-11-30T13:18:27Z",
      "duration": 2533,
      "position": "mid",
      "champion": {
        "id": "Syndra",
        "name": "Syndra"
      },
      "win": true,
      "kills": 11,
      "deaths": 12,
      "assists": 11,
      "cs": 247,
      "gold": 17142,
      "damage": 40055,
      "visionScore": 45,
      "killParticipation": 39.3,
      "damageShare": 20.6,
      "csAt10": 58,
      "timeline": null
    }
  ]
};
