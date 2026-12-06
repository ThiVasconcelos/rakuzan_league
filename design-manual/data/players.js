// Real player cards: Pitbull, Bigode, Jovi and Gala, plus Koba (no Riot
// account yet) for that state — the JSON of GET /api/players/{id}/card (v2,
// with each view's games per role, the role's headline tiles and recent
// form) — and Pitbull's "Mais detalhes" (GET /api/players/{id}/details?view=ranked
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
    "games": 564,
    "rank": {
      "tier": "DIAMOND",
      "division": "I",
      "lp": 25,
      "wins": 434,
      "losses": 444
    },
    "stats": {
      "kda": 2.07,
      "csPerMin": 6.3,
      "winRate": 49.4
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
                "score": 60,
                "anchors": {
                  "floor": 31.7,
                  "typical": 50,
                  "excellence": 72
                }
              },
              {
                "key": "takedownsPerMin",
                "value": 0.54,
                "unit": "perMin",
                "agg": "median",
                "score": 62,
                "anchors": {
                  "floor": 0.26,
                  "typical": 0.53,
                  "excellence": 0.71
                }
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
                "score": 64,
                "anchors": {
                  "floor": 365,
                  "typical": 685,
                  "excellence": 930
                }
              },
              {
                "key": "damageShare",
                "value": 19.5,
                "unit": "percent",
                "agg": "median",
                "score": 66,
                "anchors": {
                  "floor": 12,
                  "typical": 18.6,
                  "excellence": 24
                }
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
                "score": 56,
                "anchors": {
                  "floor": 0.34,
                  "typical": 0.21,
                  "excellence": 0.13
                }
              },
              {
                "key": "deadShare",
                "value": 11.1,
                "unit": "percent",
                "agg": "median",
                "score": 57,
                "anchors": {
                  "floor": 18,
                  "typical": 10.4,
                  "excellence": 6
                }
              }
            ]
          },
          "farming": {
            "score": 78,
            "kind": "standard",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 6.75,
                "unit": "perMin",
                "agg": "median",
                "score": 78,
                "anchors": {
                  "floor": 5,
                  "typical": 6.13,
                  "excellence": 8.2
                }
              }
            ]
          },
          "gold": {
            "score": 62,
            "kind": "standard",
            "games": 200,
            "small": false,
            "metrics": [
              {
                "key": "goldPerMin",
                "value": 453.13,
                "unit": "perMin",
                "agg": "median",
                "score": 62,
                "anchors": {
                  "floor": 360,
                  "typical": 450,
                  "excellence": 505
                }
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
                "score": 64,
                "anchors": {
                  "floor": 0.51,
                  "typical": 0.87,
                  "excellence": 1.8
                }
              },
              {
                "key": "controlWardsPerMin",
                "value": 0.03,
                "unit": "perMin",
                "agg": "mean",
                "score": 45,
                "anchors": {
                  "floor": 0,
                  "typical": 0.06,
                  "excellence": 0.29
                }
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.12,
                "unit": "perMin",
                "agg": "median",
                "score": 61,
                "anchors": {
                  "floor": 0,
                  "typical": 0.11,
                  "excellence": 0.39
                }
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
                "score": 52,
                "anchors": {
                  "floor": 54,
                  "typical": 67.5,
                  "excellence": 78
                }
              },
              {
                "key": "maxCsLead",
                "value": 17,
                "unit": "count",
                "agg": "median",
                "score": 56,
                "anchors": {
                  "floor": 4,
                  "typical": 19.25,
                  "excellence": 39.71
                }
              },
              {
                "key": "laningLead",
                "value": 6.2,
                "unit": "percent",
                "agg": "mean",
                "score": 47,
                "anchors": {
                  "floor": 0,
                  "typical": 11.1,
                  "excellence": 41.1
                }
              }
            ]
          },
          "precision": {
            "score": 67,
            "kind": "league",
            "games": 138,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsHitPerMin",
                "value": 0.85,
                "unit": "perMin",
                "agg": "median",
                "score": 67,
                "anchors": {
                  "floor": 0.28,
                  "typical": 0.74,
                  "excellence": 1.34
                }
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
                "score": 60,
                "anchors": {
                  "floor": 0.21,
                  "typical": 0.75,
                  "excellence": 1.38
                }
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.08,
                "unit": "perMin",
                "agg": "mean",
                "score": 62,
                "anchors": {
                  "floor": 0,
                  "typical": 0.08,
                  "excellence": 0.15
                }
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
        "games": 45,
        "winRate": 46.7,
        "kda": 2.23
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
          "id": "Shyvana",
          "name": "Shyvana"
        },
        "games": 32,
        "winRate": 62.5
      },
      {
        "kind": "pentakills",
        "count": 2
      }
    ],
    "roles": {
      "ranked": [
        {
          "position": "top",
          "games": 93,
          "wins": 43
        },
        {
          "position": "jungle",
          "games": 200,
          "wins": 104
        },
        {
          "position": "mid",
          "games": 165,
          "wins": 81
        },
        {
          "position": "bot",
          "games": 51,
          "wins": 23
        },
        {
          "position": "support",
          "games": 55,
          "wins": 26
        }
      ],
      "league": [
        {
          "position": "top",
          "games": 0,
          "wins": 0
        },
        {
          "position": "jungle",
          "games": 0,
          "wins": 0
        },
        {
          "position": "mid",
          "games": 0,
          "wins": 0
        },
        {
          "position": "bot",
          "games": 0,
          "wins": 0
        },
        {
          "position": "support",
          "games": 0,
          "wins": 0
        }
      ]
    },
    "headlines": {
      "ranked": [
        {
          "key": "killParticipation",
          "value": 50,
          "unit": "percent",
          "agg": "median",
          "games": 200,
          "reference": 50,
          "small": false
        },
        {
          "key": "epicShare",
          "value": 92.3,
          "unit": "percent",
          "agg": "mean",
          "games": 166,
          "reference": 95.7,
          "small": false
        },
        {
          "key": "gankKills",
          "value": 1.33,
          "unit": "count",
          "agg": "mean",
          "games": 200,
          "reference": 1.33,
          "small": false
        },
        {
          "key": "csPerMin",
          "value": 6.75,
          "unit": "perMin",
          "agg": "median",
          "games": 200,
          "reference": 6.72,
          "small": false
        }
      ],
      "league": []
    },
    "form": {
      "recent": 20,
      "games": 200,
      "blocks": [
        {
          "key": "winRate",
          "unit": "percent",
          "agg": "rate",
          "recent": 40,
          "season": 52
        },
        {
          "key": "kda",
          "unit": "ratio",
          "agg": "ratio",
          "recent": 2.05,
          "season": 2.38
        },
        {
          "key": "killParticipation",
          "unit": "percent",
          "agg": "median",
          "recent": 50.7,
          "season": 50
        },
        {
          "key": "epicShare",
          "unit": "percent",
          "agg": "mean",
          "recent": 91.7,
          "season": 92.3
        }
      ]
    }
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
    "games": 333,
    "rank": {
      "tier": "MASTER",
      "division": "I",
      "lp": 0,
      "wins": 316,
      "losses": 303
    },
    "stats": {
      "kda": 2.09,
      "csPerMin": 7.5,
      "winRate": 51.1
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
        "games": 306,
        "position": "top",
        "values": {
          "fighting": {
            "score": 54,
            "kind": "league",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "killParticipation",
                "value": 31,
                "unit": "percent",
                "agg": "median",
                "score": 54,
                "anchors": {
                  "floor": 16.7,
                  "typical": 34.4,
                  "excellence": 51
                }
              },
              {
                "key": "takedownsPerMin",
                "value": 0.32,
                "unit": "perMin",
                "agg": "median",
                "score": 54,
                "anchors": {
                  "floor": 0.15,
                  "typical": 0.37,
                  "excellence": 0.52
                }
              }
            ]
          },
          "damage": {
            "score": 55,
            "kind": "standard",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "damagePerMin",
                "value": 717.57,
                "unit": "perMin",
                "agg": "median",
                "score": 54,
                "anchors": {
                  "floor": 455,
                  "typical": 785,
                  "excellence": 980
                }
              },
              {
                "key": "damageShare",
                "value": 20.6,
                "unit": "percent",
                "agg": "median",
                "score": 56,
                "anchors": {
                  "floor": 14,
                  "typical": 21.5,
                  "excellence": 26
                }
              }
            ]
          },
          "survival": {
            "score": 83,
            "kind": "standard",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "deathsPerMin",
                "value": 0.16,
                "unit": "perMin",
                "agg": "median",
                "score": 83,
                "anchors": {
                  "floor": 0.36,
                  "typical": 0.21,
                  "excellence": 0.13
                }
              },
              {
                "key": "deadShare",
                "value": 8.7,
                "unit": "percent",
                "agg": "median",
                "score": 82,
                "anchors": {
                  "floor": 19,
                  "typical": 11.7,
                  "excellence": 6.5
                }
              }
            ]
          },
          "farming": {
            "score": 80,
            "kind": "standard",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 7.81,
                "unit": "perMin",
                "agg": "median",
                "score": 80,
                "anchors": {
                  "floor": 5.46,
                  "typical": 6.93,
                  "excellence": 9.2
                }
              }
            ]
          },
          "gold": {
            "score": 59,
            "kind": "standard",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "goldPerMin",
                "value": 405.6,
                "unit": "perMin",
                "agg": "median",
                "score": 59,
                "anchors": {
                  "floor": 325,
                  "typical": 410,
                  "excellence": 460
                }
              }
            ]
          },
          "vision": {
            "score": 53,
            "kind": "standard",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "visionPerMin",
                "value": 0.77,
                "unit": "perMin",
                "agg": "median",
                "score": 60,
                "anchors": {
                  "floor": 0.47,
                  "typical": 0.76,
                  "excellence": 1.35
                }
              },
              {
                "key": "controlWardsPerMin",
                "value": 0,
                "unit": "perMin",
                "agg": "mean",
                "score": 30,
                "anchors": {
                  "floor": 0,
                  "typical": 0.02,
                  "excellence": 0.15
                }
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.04,
                "unit": "perMin",
                "agg": "median",
                "score": 62,
                "anchors": {
                  "floor": 0,
                  "typical": 0.04,
                  "excellence": 0.18
                }
              }
            ]
          },
          "earlyGame": {
            "score": 60,
            "kind": "league",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "csAt10",
                "value": 75,
                "unit": "count",
                "agg": "median",
                "score": 69,
                "anchors": {
                  "floor": 51,
                  "typical": 70,
                  "excellence": 91
                }
              },
              {
                "key": "maxCsLead",
                "value": 19,
                "unit": "count",
                "agg": "median",
                "score": 57,
                "anchors": {
                  "floor": 1,
                  "typical": 21,
                  "excellence": 41.7
                }
              },
              {
                "key": "laningLead",
                "value": 15.5,
                "unit": "percent",
                "agg": "mean",
                "score": 55,
                "anchors": {
                  "floor": 0,
                  "typical": 18.7,
                  "excellence": 48.7
                }
              }
            ]
          },
          "precision": {
            "score": 46,
            "kind": "league",
            "games": 63,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsHitPerMin",
                "value": 0.47,
                "unit": "perMin",
                "agg": "median",
                "score": 46,
                "anchors": {
                  "floor": 0.22,
                  "typical": 0.74,
                  "excellence": 1.33
                }
              }
            ]
          },
          "evasion": {
            "score": 63,
            "kind": "league",
            "games": 306,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsDodgedPerMin",
                "value": 0.64,
                "unit": "perMin",
                "agg": "median",
                "score": 62,
                "anchors": {
                  "floor": 0.12,
                  "typical": 0.61,
                  "excellence": 1.24
                }
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.08,
                "unit": "perMin",
                "agg": "mean",
                "score": 64,
                "anchors": {
                  "floor": 0,
                  "typical": 0.07,
                  "excellence": 0.14
                }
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
        "games": 57,
        "winRate": 43.9,
        "kda": 1.67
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
        "kind": "axis",
        "view": "ranked",
        "axis": "farming",
        "value": 80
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
          "id": "Garen",
          "name": "Garen"
        },
        "games": 72,
        "winRate": 61.1
      },
      {
        "kind": "champion",
        "champion": {
          "id": "MonkeyKing",
          "name": "Wukong"
        },
        "games": 15,
        "winRate": 60
      }
    ],
    "roles": {
      "ranked": [
        {
          "position": "top",
          "games": 306,
          "wins": 159
        },
        {
          "position": "jungle",
          "games": 10,
          "wins": 4
        },
        {
          "position": "mid",
          "games": 8,
          "wins": 5
        },
        {
          "position": "bot",
          "games": 1,
          "wins": 1
        },
        {
          "position": "support",
          "games": 8,
          "wins": 2
        }
      ],
      "league": [
        {
          "position": "top",
          "games": 0,
          "wins": 0
        },
        {
          "position": "jungle",
          "games": 0,
          "wins": 0
        },
        {
          "position": "mid",
          "games": 0,
          "wins": 0
        },
        {
          "position": "bot",
          "games": 0,
          "wins": 0
        },
        {
          "position": "support",
          "games": 0,
          "wins": 0
        }
      ]
    },
    "headlines": {
      "ranked": [
        {
          "key": "laningLead",
          "value": 15.5,
          "unit": "percent",
          "agg": "rate",
          "games": 304,
          "reference": 18.7,
          "small": false
        },
        {
          "key": "csPerMin",
          "value": 7.81,
          "unit": "perMin",
          "agg": "median",
          "games": 306,
          "reference": 7.12,
          "small": false
        },
        {
          "key": "damageShare",
          "value": 20.6,
          "unit": "percent",
          "agg": "median",
          "games": 306,
          "reference": 21.5,
          "small": false
        },
        {
          "key": "maxCsLead",
          "value": 19,
          "unit": "count",
          "agg": "median",
          "games": 305,
          "reference": 21,
          "small": false
        }
      ],
      "league": []
    },
    "form": {
      "recent": 20,
      "games": 306,
      "blocks": [
        {
          "key": "winRate",
          "unit": "percent",
          "agg": "rate",
          "recent": 35,
          "season": 52
        },
        {
          "key": "kda",
          "unit": "ratio",
          "agg": "ratio",
          "recent": 1.48,
          "season": 2.04
        },
        {
          "key": "killParticipation",
          "unit": "percent",
          "agg": "median",
          "recent": 35.3,
          "season": 31
        },
        {
          "key": "laningLead",
          "unit": "percent",
          "agg": "rate",
          "recent": 5,
          "season": 15.5
        }
      ]
    }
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
                "score": 65,
                "anchors": {
                  "floor": 29.6,
                  "typical": 48.7,
                  "excellence": 65
                }
              },
              {
                "key": "takedownsPerMin",
                "value": 0.56,
                "unit": "perMin",
                "agg": "median",
                "score": 67,
                "anchors": {
                  "floor": 0.23,
                  "typical": 0.53,
                  "excellence": 0.71
                }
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
                "score": 63,
                "anchors": {
                  "floor": 475,
                  "typical": 865,
                  "excellence": 1090
                }
              },
              {
                "key": "damageShare",
                "value": 24.7,
                "unit": "percent",
                "agg": "median",
                "score": 67,
                "anchors": {
                  "floor": 15,
                  "typical": 23.5,
                  "excellence": 30
                }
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
                "score": 53,
                "anchors": {
                  "floor": 0.37,
                  "typical": 0.23,
                  "excellence": 0.14
                }
              },
              {
                "key": "deadShare",
                "value": 11.6,
                "unit": "percent",
                "agg": "median",
                "score": 55,
                "anchors": {
                  "floor": 17,
                  "typical": 10.6,
                  "excellence": 6.5
                }
              }
            ]
          },
          "farming": {
            "score": 47,
            "kind": "standard",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 6.98,
                "unit": "perMin",
                "agg": "median",
                "score": 47,
                "anchors": {
                  "floor": 6.08,
                  "typical": 7.63,
                  "excellence": 10
                }
              }
            ]
          },
          "gold": {
            "score": 59,
            "kind": "standard",
            "games": 245,
            "small": false,
            "metrics": [
              {
                "key": "goldPerMin",
                "value": 476.95,
                "unit": "perMin",
                "agg": "median",
                "score": 59,
                "anchors": {
                  "floor": 375,
                  "typical": 480,
                  "excellence": 535
                }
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
                "score": 42,
                "anchors": {
                  "floor": 0.36,
                  "typical": 0.62,
                  "excellence": 1.35
                }
              },
              {
                "key": "controlWardsPerMin",
                "value": 0,
                "unit": "perMin",
                "agg": "mean",
                "score": 30,
                "anchors": {
                  "floor": 0,
                  "typical": 0.02,
                  "excellence": 0.15
                }
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.08,
                "unit": "perMin",
                "agg": "median",
                "score": 61,
                "anchors": {
                  "floor": 0,
                  "typical": 0.07,
                  "excellence": 0.35
                }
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
                "score": 52,
                "anchors": {
                  "floor": 48,
                  "typical": 63,
                  "excellence": 91
                }
              },
              {
                "key": "maxCsLead",
                "value": 18.5,
                "unit": "count",
                "agg": "median",
                "score": 58,
                "anchors": {
                  "floor": 1,
                  "typical": 19.8,
                  "excellence": 38.34
                }
              },
              {
                "key": "laningLead",
                "value": 10.4,
                "unit": "percent",
                "agg": "mean",
                "score": 56,
                "anchors": {
                  "floor": 0,
                  "typical": 12.1,
                  "excellence": 42.1
                }
              }
            ]
          },
          "precision": {
            "score": 62,
            "kind": "league",
            "games": 232,
            "small": false,
            "metrics": [
              {
                "key": "skillshotsHitPerMin",
                "value": 1.26,
                "unit": "perMin",
                "agg": "median",
                "score": 62,
                "anchors": {
                  "floor": 0.44,
                  "typical": 1.18,
                  "excellence": 2.88
                }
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
                "score": 62,
                "anchors": {
                  "floor": 0.31,
                  "typical": 0.89,
                  "excellence": 1.72
                }
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.11,
                "unit": "perMin",
                "agg": "mean",
                "score": 71,
                "anchors": {
                  "floor": 0,
                  "typical": 0.09,
                  "excellence": 0.18
                }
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
    ],
    "roles": {
      "ranked": [
        {
          "position": "top",
          "games": 38,
          "wins": 22
        },
        {
          "position": "jungle",
          "games": 122,
          "wins": 63
        },
        {
          "position": "mid",
          "games": 51,
          "wins": 28
        },
        {
          "position": "bot",
          "games": 245,
          "wins": 121
        },
        {
          "position": "support",
          "games": 15,
          "wins": 4
        }
      ],
      "league": [
        {
          "position": "top",
          "games": 0,
          "wins": 0
        },
        {
          "position": "jungle",
          "games": 0,
          "wins": 0
        },
        {
          "position": "mid",
          "games": 0,
          "wins": 0
        },
        {
          "position": "bot",
          "games": 0,
          "wins": 0
        },
        {
          "position": "support",
          "games": 0,
          "wins": 0
        }
      ]
    },
    "headlines": {
      "ranked": [
        {
          "key": "csPerMin",
          "value": 6.98,
          "unit": "perMin",
          "agg": "median",
          "games": 245,
          "reference": 7.46,
          "small": false
        },
        {
          "key": "damageShare",
          "value": 24.7,
          "unit": "percent",
          "agg": "median",
          "games": 245,
          "reference": 23.5,
          "small": false
        },
        {
          "key": "goldPerMin",
          "value": 476.95,
          "unit": "perMin",
          "agg": "median",
          "games": 245,
          "reference": 478.2,
          "small": false
        },
        {
          "key": "damagePerMin",
          "value": 884.57,
          "unit": "perMin",
          "agg": "median",
          "games": 245,
          "reference": 864.8,
          "small": false
        }
      ],
      "league": []
    },
    "form": {
      "recent": 20,
      "games": 245,
      "blocks": [
        {
          "key": "winRate",
          "unit": "percent",
          "agg": "rate",
          "recent": 60,
          "season": 49.4
        },
        {
          "key": "kda",
          "unit": "ratio",
          "agg": "ratio",
          "recent": 2.68,
          "season": 2.24
        },
        {
          "key": "killParticipation",
          "unit": "percent",
          "agg": "median",
          "recent": 50.5,
          "season": 51
        },
        {
          "key": "csPerMin",
          "unit": "perMin",
          "agg": "median",
          "recent": 7.64,
          "season": 6.98
        }
      ]
    }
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
                "score": 81,
                "anchors": {
                  "floor": 29.6,
                  "typical": 48.7,
                  "excellence": 65
                }
              },
              {
                "key": "takedownsPerMin",
                "value": 0.77,
                "unit": "perMin",
                "agg": "median",
                "score": 95,
                "anchors": {
                  "floor": 0.23,
                  "typical": 0.53,
                  "excellence": 0.71
                }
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
                "score": 99,
                "anchors": {
                  "floor": 475,
                  "typical": 865,
                  "excellence": 1090
                }
              },
              {
                "key": "damageShare",
                "value": 30.9,
                "unit": "percent",
                "agg": "median",
                "score": 92,
                "anchors": {
                  "floor": 15,
                  "typical": 23.5,
                  "excellence": 30
                }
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
                "score": 54,
                "anchors": {
                  "floor": 0.37,
                  "typical": 0.23,
                  "excellence": 0.14
                }
              },
              {
                "key": "deadShare",
                "value": 13.4,
                "unit": "percent",
                "agg": "median",
                "score": 50,
                "anchors": {
                  "floor": 17,
                  "typical": 10.6,
                  "excellence": 6.5
                }
              }
            ]
          },
          "farming": {
            "score": 74,
            "kind": "standard",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "csPerMin",
                "value": 8.23,
                "unit": "perMin",
                "agg": "median",
                "score": 74,
                "anchors": {
                  "floor": 6.08,
                  "typical": 7.63,
                  "excellence": 10
                }
              }
            ]
          },
          "gold": {
            "score": 99,
            "kind": "standard",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "goldPerMin",
                "value": 589.49,
                "unit": "perMin",
                "agg": "median",
                "score": 99,
                "anchors": {
                  "floor": 375,
                  "typical": 480,
                  "excellence": 535
                }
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
                "score": 59,
                "anchors": {
                  "floor": 0.36,
                  "typical": 0.62,
                  "excellence": 1.35
                }
              },
              {
                "key": "controlWardsPerMin",
                "value": 0,
                "unit": "perMin",
                "agg": "mean",
                "score": 32,
                "anchors": {
                  "floor": 0,
                  "typical": 0.02,
                  "excellence": 0.15
                }
              },
              {
                "key": "wardsKilledPerMin",
                "value": 0.13,
                "unit": "perMin",
                "agg": "median",
                "score": 66,
                "anchors": {
                  "floor": 0,
                  "typical": 0.07,
                  "excellence": 0.35
                }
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
                "score": 64,
                "anchors": {
                  "floor": 48,
                  "typical": 63,
                  "excellence": 91
                }
              },
              {
                "key": "maxCsLead",
                "value": 53,
                "unit": "count",
                "agg": "median",
                "score": 99,
                "anchors": {
                  "floor": 1,
                  "typical": 19.8,
                  "excellence": 38.34
                }
              },
              {
                "key": "laningLead",
                "value": 22.2,
                "unit": "percent",
                "agg": "mean",
                "score": 70,
                "anchors": {
                  "floor": 0,
                  "typical": 12.1,
                  "excellence": 42.1
                }
              }
            ]
          },
          "precision": {
            "score": 47,
            "kind": "league",
            "games": 27,
            "small": true,
            "metrics": [
              {
                "key": "skillshotsHitPerMin",
                "value": 0.77,
                "unit": "perMin",
                "agg": "median",
                "score": 47,
                "anchors": {
                  "floor": 0.44,
                  "typical": 1.18,
                  "excellence": 2.88
                }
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
                "score": 62,
                "anchors": {
                  "floor": 0.31,
                  "typical": 0.89,
                  "excellence": 1.72
                }
              },
              {
                "key": "quickDodgesPerMin",
                "value": 0.13,
                "unit": "perMin",
                "agg": "mean",
                "score": 75,
                "anchors": {
                  "floor": 0,
                  "typical": 0.09,
                  "excellence": 0.18
                }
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
        "axis": "gold",
        "value": 99
      },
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
    ],
    "roles": {
      "ranked": [
        {
          "position": "top",
          "games": 6,
          "wins": 1
        },
        {
          "position": "jungle",
          "games": 8,
          "wins": 5
        },
        {
          "position": "mid",
          "games": 1,
          "wins": 0
        },
        {
          "position": "bot",
          "games": 27,
          "wins": 15
        },
        {
          "position": "support",
          "games": 0,
          "wins": 0
        }
      ],
      "league": [
        {
          "position": "top",
          "games": 0,
          "wins": 0
        },
        {
          "position": "jungle",
          "games": 0,
          "wins": 0
        },
        {
          "position": "mid",
          "games": 0,
          "wins": 0
        },
        {
          "position": "bot",
          "games": 0,
          "wins": 0
        },
        {
          "position": "support",
          "games": 0,
          "wins": 0
        }
      ]
    },
    "headlines": {
      "ranked": [
        {
          "key": "csPerMin",
          "value": 8.23,
          "unit": "perMin",
          "agg": "median",
          "games": 27,
          "reference": 7.46,
          "small": true
        },
        {
          "key": "damageShare",
          "value": 30.9,
          "unit": "percent",
          "agg": "median",
          "games": 27,
          "reference": 23.5,
          "small": true
        },
        {
          "key": "goldPerMin",
          "value": 589.49,
          "unit": "perMin",
          "agg": "median",
          "games": 27,
          "reference": 478.2,
          "small": true
        },
        {
          "key": "damagePerMin",
          "value": 1211.39,
          "unit": "perMin",
          "agg": "median",
          "games": 27,
          "reference": 864.8,
          "small": true
        }
      ],
      "league": []
    },
    "form": null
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
    "highlights": [],
    "roles": {
      "ranked": [
        {
          "position": "top",
          "games": 0,
          "wins": 0
        },
        {
          "position": "jungle",
          "games": 0,
          "wins": 0
        },
        {
          "position": "mid",
          "games": 0,
          "wins": 0
        },
        {
          "position": "bot",
          "games": 0,
          "wins": 0
        },
        {
          "position": "support",
          "games": 0,
          "wins": 0
        }
      ],
      "league": [
        {
          "position": "top",
          "games": 0,
          "wins": 0
        },
        {
          "position": "jungle",
          "games": 0,
          "wins": 0
        },
        {
          "position": "mid",
          "games": 0,
          "wins": 0
        },
        {
          "position": "bot",
          "games": 0,
          "wins": 0
        },
        {
          "position": "support",
          "games": 0,
          "wins": 0
        }
      ]
    },
    "headlines": {
      "ranked": [],
      "league": []
    },
    "form": null
  }
];
window.MANUAL_DETAILS = {
  "details": {
    "view": "ranked",
    "status": "ok",
    "queue": "solo",
    "position": "jungle",
    "champion": null,
    "games": 200,
    "roles": [
      {
        "position": "top",
        "games": 93,
        "wins": 43
      },
      {
        "position": "jungle",
        "games": 200,
        "wins": 104
      },
      {
        "position": "mid",
        "games": 165,
        "wins": 81
      },
      {
        "position": "bot",
        "games": 51,
        "wins": 23
      },
      {
        "position": "support",
        "games": 55,
        "wins": 26
      }
    ],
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
            "reference": 0.113,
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
            "reference": 0.703,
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
            "value": 0.85,
            "perGame": null,
            "games": 138,
            "reference": 0.74,
            "axis": "precision"
          },
          {
            "key": "earlySkillshotsHit",
            "agg": "median",
            "unit": "count",
            "value": 3,
            "perGame": null,
            "games": 138,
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
            "reference": 19770,
            "axis": null
          },
          {
            "key": "damagePerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 714.1,
            "perGame": null,
            "games": 200,
            "reference": 685.2,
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
            "reference": 43.29,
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
            "reference": 1055,
            "axis": null
          },
          {
            "key": "mitigatedPerMin",
            "agg": "median",
            "unit": "perMin",
            "value": 695.8,
            "perGame": null,
            "games": 200,
            "reference": 797.6,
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
            "reference": 2.113,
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
            "reference": 451.1,
            "axis": "gold"
          },
          {
            "key": "bountyGold",
            "agg": "mean",
            "unit": "count",
            "value": 272.21,
            "perGame": null,
            "games": 200,
            "reference": 244.5,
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
            "reference": 1.092,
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
            "key": "controlWardsPerMin",
            "agg": "mean",
            "unit": "perMin",
            "value": 0.03,
            "perGame": null,
            "games": 200,
            "reference": 0.05,
            "axis": "vision"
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
            "reference": 0.072,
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
            "reference": 11.2,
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
            "reference": 0.054,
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
    "timeline": {
      "games": 10,
      "goldAt": [
        {
          "minute": 5,
          "value": 1857.6,
          "games": 10
        },
        {
          "minute": 10,
          "value": 3676.1,
          "games": 10
        },
        {
          "minute": 15,
          "value": 5643.1,
          "games": 10
        },
        {
          "minute": 20,
          "value": 7685.38,
          "games": 8
        },
        {
          "minute": 25,
          "value": 9740.71,
          "games": 7
        },
        {
          "minute": 30,
          "value": 11927.5,
          "games": 4
        }
      ],
      "laneDiff": [
        {
          "minute": 10,
          "gold": -163.8,
          "cs": -4,
          "xp": -176.8,
          "level": -0.1,
          "games": 10
        },
        {
          "minute": 15,
          "gold": -608.6,
          "cs": -11.1,
          "xp": -482.8,
          "level": -0.5,
          "games": 10
        }
      ],
      "earlyTakedowns": 3.3,
      "points": {
        "kills": [
          [
            0.871,
            0.775,
            6
          ],
          [
            0.82,
            0.869,
            8
          ],
          [
            0.674,
            0.913,
            10
          ],
          [
            0.878,
            0.753,
            16
          ],
          [
            0.721,
            0.673,
            2
          ],
          [
            0.741,
            0.923,
            4
          ],
          [
            0.771,
            0.883,
            4
          ],
          [
            0.763,
            0.924,
            10
          ],
          [
            0.538,
            0.639,
            13
          ],
          [
            0.623,
            0.769,
            13
          ],
          [
            0.817,
            0.834,
            16
          ],
          [
            0.824,
            0.86,
            16
          ],
          [
            0.855,
            0.814,
            17
          ],
          [
            0.934,
            0.586,
            9
          ],
          [
            0.786,
            0.876,
            10
          ],
          [
            0.903,
            0.395,
            25
          ],
          [
            0.714,
            0.668,
            3
          ],
          [
            0.936,
            0.563,
            4
          ],
          [
            0.951,
            0.685,
            4
          ],
          [
            0.561,
            0.473,
            6
          ],
          [
            0.267,
            0.12,
            13
          ],
          [
            0.65,
            0.32,
            17
          ],
          [
            0.53,
            0.074,
            19
          ],
          [
            0.442,
            0.516,
            2
          ],
          [
            0.564,
            0.932,
            14
          ],
          [
            0.06,
            0.292,
            15
          ],
          [
            0.287,
            0.121,
            25
          ],
          [
            0.926,
            0.752,
            3
          ],
          [
            0.908,
            0.837,
            7
          ],
          [
            0.28,
            0.303,
            21
          ],
          [
            0.811,
            0.691,
            6
          ],
          [
            0.806,
            0.639,
            6
          ],
          [
            0.103,
            0.473,
            14
          ],
          [
            0.06,
            0.471,
            17
          ],
          [
            0.156,
            0.723,
            20
          ],
          [
            0.441,
            0.325,
            22
          ],
          [
            0.182,
            0.709,
            28
          ],
          [
            0.115,
            0.269,
            29
          ],
          [
            0.638,
            0.38,
            4
          ],
          [
            0.886,
            0.678,
            9
          ]
        ],
        "deaths": [
          [
            0.844,
            0.795,
            2
          ],
          [
            0.768,
            0.897,
            10
          ],
          [
            0.775,
            0.887,
            15
          ],
          [
            0.57,
            0.2,
            18
          ],
          [
            0.366,
            0.133,
            1
          ],
          [
            0.146,
            0.183,
            6
          ],
          [
            0.099,
            0.142,
            9
          ],
          [
            0.248,
            0.268,
            12
          ],
          [
            0.134,
            0.18,
            13
          ],
          [
            0.092,
            0.723,
            15
          ],
          [
            0.232,
            0.245,
            17
          ],
          [
            0.095,
            0.151,
            18
          ],
          [
            0.066,
            0.562,
            20
          ],
          [
            0.247,
            0.313,
            22
          ],
          [
            0.779,
            0.921,
            4
          ],
          [
            0.816,
            0.846,
            8
          ],
          [
            0.833,
            0.907,
            9
          ],
          [
            0.744,
            0.877,
            11
          ],
          [
            0.797,
            0.886,
            15
          ],
          [
            0.771,
            0.892,
            17
          ],
          [
            0.512,
            0.245,
            18
          ],
          [
            0.474,
            0.504,
            19
          ],
          [
            0.464,
            0.427,
            20
          ],
          [
            0.713,
            0.273,
            24
          ],
          [
            0.389,
            0.394,
            27
          ],
          [
            0.903,
            0.206,
            28
          ],
          [
            0.818,
            0.693,
            4
          ],
          [
            0.911,
            0.689,
            9
          ],
          [
            0.942,
            0.454,
            23
          ],
          [
            0.908,
            0.393,
            25
          ],
          [
            0.367,
            0.554,
            8
          ],
          [
            0.285,
            0.112,
            20
          ],
          [
            0.879,
            0.694,
            22
          ],
          [
            0.834,
            0.64,
            29
          ],
          [
            0.689,
            0.697,
            6
          ],
          [
            0.751,
            0.669,
            17
          ],
          [
            0.602,
            0.539,
            18
          ],
          [
            0.365,
            0.37,
            21
          ],
          [
            0.871,
            0.606,
            23
          ],
          [
            0.482,
            0.25,
            27
          ],
          [
            0.535,
            0.76,
            29
          ],
          [
            0.573,
            0.586,
            3
          ],
          [
            0.431,
            0.468,
            10
          ],
          [
            0.466,
            0.504,
            11
          ],
          [
            0.521,
            0.554,
            13
          ],
          [
            0.362,
            0.653,
            15
          ],
          [
            0.842,
            0.789,
            17
          ],
          [
            0.178,
            0.235,
            20
          ],
          [
            0.529,
            0.653,
            22
          ],
          [
            0.072,
            0.12,
            23
          ],
          [
            0.557,
            0.058,
            28
          ],
          [
            0.872,
            0.513,
            31
          ],
          [
            0.084,
            0.836,
            32
          ],
          [
            0.852,
            0.703,
            14
          ],
          [
            0.731,
            0.765,
            17
          ],
          [
            0.283,
            0.369,
            21
          ],
          [
            0.596,
            0.557,
            22
          ],
          [
            0.515,
            0.6,
            23
          ],
          [
            0.501,
            0.524,
            3
          ],
          [
            0.806,
            0.606,
            6
          ],
          [
            0.475,
            0.531,
            7
          ],
          [
            0.37,
            0.582,
            10
          ],
          [
            0.179,
            0.235,
            13
          ],
          [
            0.518,
            0.495,
            15
          ],
          [
            0.487,
            0.571,
            16
          ],
          [
            0.127,
            0.63,
            26
          ],
          [
            0.094,
            0.14,
            29
          ],
          [
            0.116,
            0.839,
            32
          ],
          [
            0.599,
            0.347,
            4
          ],
          [
            0.293,
            0.196,
            7
          ],
          [
            0.922,
            0.375,
            9
          ],
          [
            0.644,
            0.81,
            13
          ]
        ],
        "assists": [
          [
            0.886,
            0.73,
            2
          ],
          [
            0.154,
            0.712,
            15
          ],
          [
            0.74,
            0.888,
            8
          ],
          [
            0.568,
            0.56,
            13
          ],
          [
            0.795,
            0.692,
            26
          ],
          [
            0.906,
            0.176,
            28
          ],
          [
            0.948,
            0.525,
            25
          ],
          [
            0.687,
            0.658,
            3
          ],
          [
            0.53,
            0.424,
            11
          ],
          [
            0.459,
            0.355,
            12
          ],
          [
            0.749,
            0.576,
            18
          ],
          [
            0.771,
            0.538,
            18
          ],
          [
            0.909,
            0.774,
            22
          ],
          [
            0.87,
            0.873,
            8
          ],
          [
            0.504,
            0.885,
            14
          ],
          [
            0.695,
            0.812,
            14
          ],
          [
            0.811,
            0.517,
            23
          ],
          [
            0.894,
            0.543,
            23
          ],
          [
            0.787,
            0.78,
            25
          ],
          [
            0.792,
            0.742,
            28
          ],
          [
            0.576,
            0.664,
            29
          ],
          [
            0.611,
            0.624,
            3
          ],
          [
            0.518,
            0.542,
            8
          ],
          [
            0.911,
            0.703,
            3
          ],
          [
            0.915,
            0.779,
            3
          ],
          [
            0.878,
            0.727,
            4
          ],
          [
            0.827,
            0.857,
            5
          ],
          [
            0.818,
            0.909,
            5
          ],
          [
            0.928,
            0.722,
            6
          ],
          [
            0.938,
            0.705,
            7
          ],
          [
            0.442,
            0.423,
            8
          ],
          [
            0.796,
            0.475,
            9
          ],
          [
            0.916,
            0.703,
            10
          ],
          [
            0.939,
            0.747,
            10
          ],
          [
            0.772,
            0.682,
            10
          ],
          [
            0.839,
            0.651,
            12
          ],
          [
            0.38,
            0.37,
            13
          ],
          [
            0.912,
            0.697,
            14
          ],
          [
            0.861,
            0.707,
            14
          ],
          [
            0.538,
            0.535,
            19
          ],
          [
            0.35,
            0.618,
            19
          ],
          [
            0.384,
            0.56,
            19
          ],
          [
            0.421,
            0.351,
            21
          ],
          [
            0.49,
            0.687,
            24
          ],
          [
            0.585,
            0.767,
            25
          ],
          [
            0.168,
            0.133,
            26
          ],
          [
            0.25,
            0.405,
            29
          ],
          [
            0.229,
            0.419,
            29
          ],
          [
            0.33,
            0.471,
            29
          ],
          [
            0.239,
            0.387,
            29
          ],
          [
            0.34,
            0.408,
            29
          ],
          [
            0.343,
            0.432,
            14
          ],
          [
            0.652,
            0.54,
            22
          ],
          [
            0.119,
            0.701,
            26
          ],
          [
            0.09,
            0.173,
            29
          ],
          [
            0.145,
            0.897,
            31
          ],
          [
            0.229,
            0.202,
            7
          ]
        ]
      }
    },
    "champions": [
      {
        "id": "Shyvana",
        "name": "Shyvana",
        "position": "jungle",
        "games": 32
      },
      {
        "id": "Velkoz",
        "name": "Vel'Koz",
        "position": "mid",
        "games": 22
      },
      {
        "id": "MasterYi",
        "name": "Master Yi",
        "position": "jungle",
        "games": 20
      },
      {
        "id": "Rengar",
        "name": "Rengar",
        "position": "jungle",
        "games": 18
      },
      {
        "id": "Vayne",
        "name": "Vayne",
        "position": "mid",
        "games": 13
      },
      {
        "id": "Veigar",
        "name": "Veigar",
        "position": "mid",
        "games": 13
      },
      {
        "id": "XinZhao",
        "name": "Xin Zhao",
        "position": "jungle",
        "games": 13
      },
      {
        "id": "Annie",
        "name": "Annie",
        "position": "mid",
        "games": 12
      },
      {
        "id": "Talon",
        "name": "Talon",
        "position": "jungle",
        "games": 10
      }
    ],
    "minChampionGames": 10
  },
  "games": [
    {
      "matchId": "BR1_3311045289",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-05T15:18:10Z",
      "duration": 1120,
      "position": "bot",
      "champion": {
        "id": "Ezreal",
        "name": "Ezreal"
      },
      "win": false,
      "kills": 4,
      "deaths": 4,
      "assists": 1,
      "cs": 152,
      "gold": 7871,
      "damage": 12268,
      "visionScore": 12,
      "killParticipation": 83.3,
      "damageShare": 32.8,
      "csAt10": 71,
      "timeline": {
        "goldDiff10": 367,
        "csDiff10": -5,
        "xpDiff10": -68,
        "goldDiff15": -805,
        "csDiff15": -7,
        "xpDiff15": -499
      }
    },
    {
      "matchId": "BR1_3311037109",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-05T14:38:46Z",
      "duration": 1342,
      "position": "top",
      "champion": {
        "id": "Teemo",
        "name": "Teemo"
      },
      "win": false,
      "kills": 0,
      "deaths": 10,
      "assists": 1,
      "cs": 185,
      "gold": 6999,
      "damage": 13319,
      "visionScore": 16,
      "killParticipation": 10,
      "damageShare": 22.2,
      "csAt10": 76,
      "timeline": {
        "goldDiff10": -434,
        "csDiff10": 7,
        "xpDiff10": -831,
        "goldDiff15": -1153,
        "csDiff15": 0,
        "xpDiff15": -2270
      }
    },
    {
      "matchId": "BR1_3311024931",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-05T14:04:05Z",
      "duration": 1735,
      "position": "bot",
      "champion": {
        "id": "Samira",
        "name": "Samira"
      },
      "win": false,
      "kills": 9,
      "deaths": 12,
      "assists": 4,
      "cs": 189,
      "gold": 13434,
      "damage": 24101,
      "visionScore": 19,
      "killParticipation": 43.3,
      "damageShare": 21.4,
      "csAt10": 56,
      "timeline": {
        "goldDiff10": 188,
        "csDiff10": 7,
        "xpDiff10": 29,
        "goldDiff15": 782,
        "csDiff15": 0,
        "xpDiff15": 258
      }
    },
    {
      "matchId": "BR1_3311023267",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-05T13:33:48Z",
      "duration": 1543,
      "position": "bot",
      "champion": {
        "id": "Jinx",
        "name": "Jinx"
      },
      "win": false,
      "kills": 3,
      "deaths": 4,
      "assists": 1,
      "cs": 215,
      "gold": 10125,
      "damage": 9841,
      "visionScore": 18,
      "killParticipation": 44.4,
      "damageShare": 19.2,
      "csAt10": 55,
      "timeline": {
        "goldDiff10": -2061,
        "csDiff10": -22,
        "xpDiff10": -209,
        "goldDiff15": -2709,
        "csDiff15": -19,
        "xpDiff15": 211
      }
    },
    {
      "matchId": "BR1_3311014564",
      "source": "riot",
      "queue": "solo",
      "series": null,
      "playedAt": "2026-12-05T12:57:00Z",
      "duration": 1837,
      "position": "mid",
      "champion": {
        "id": "Velkoz",
        "name": "Vel'Koz"
      },
      "win": true,
      "kills": 7,
      "deaths": 4,
      "assists": 6,
      "cs": 215,
      "gold": 12613,
      "damage": 25493,
      "visionScore": 22,
      "killParticipation": 39.4,
      "damageShare": 26.9,
      "csAt10": 65,
      "timeline": {
        "goldDiff10": 941,
        "csDiff10": -6,
        "xpDiff10": -120,
        "goldDiff15": 1615,
        "csDiff15": -6,
        "xpDiff15": 531
      }
    },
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
      "timeline": {
        "goldDiff10": 318,
        "csDiff10": -9,
        "xpDiff10": -145,
        "goldDiff15": 1174,
        "csDiff15": -20,
        "xpDiff15": -38
      }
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
      "timeline": {
        "goldDiff10": -534,
        "csDiff10": 2,
        "xpDiff10": -86,
        "goldDiff15": -2774,
        "csDiff15": -15,
        "xpDiff15": -2455
      }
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
      "timeline": {
        "goldDiff10": 886,
        "csDiff10": 3,
        "xpDiff10": 852,
        "goldDiff15": 996,
        "csDiff15": 5,
        "xpDiff15": 1655
      }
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
      "timeline": {
        "goldDiff10": -927,
        "csDiff10": -7,
        "xpDiff10": -100,
        "goldDiff15": -1689,
        "csDiff15": -25,
        "xpDiff15": -298
      }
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
      "timeline": {
        "goldDiff10": -382,
        "csDiff10": -10,
        "xpDiff10": -1090,
        "goldDiff15": -1523,
        "csDiff15": -24,
        "xpDiff15": -1923
      }
    }
  ]
};
