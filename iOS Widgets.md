
「[Fable 5.2] https://developer.apple.com/design/human-interface-guidelines/widgets」

「[Fable 5.2] The following table shows supported contexts for each system family widget size:」

| Widget size                 | [[iPhone]]                                                    | [[iPad]]                                 | [[Mac]]                         | [[Apple Vision Pro]]             |
| --------------------------- | ------------------------------------------------------------- | ---------------------------------------- | ------------------------------- | -------------------------------- |
| System small                | Home Screen, Today View, StandBy, CarPlay, and Apple HomeView | Home Screen, Today View, and Lock Screen | Desktop and Notification Center | Horizontal and vertical surfaces |
| System medium               | Home Screen and Today View                                    | Home Screen and Today View               | Desktop and Notification Center | Horizontal and vertical surfaces |
| System large                | Home Screen and Today View                                    | Home Screen and Today View               | Desktop and Notification Center | Horizontal and vertical surfaces |
| System extra large          | Not supported                                                 | Home Screen and Today View               | Desktop and Notification Center | Horizontal and vertical surfaces |
| System extra large portrait | Not supported                                                 | Not supported                            | Not supported                   | Horizontal and vertical surfaces |

### 「[Fable 5.2] [Accessory widgets](https://developer.apple.com/design/human-interface-guidelines/widgets#Accessory-widgets)」

「[Fable 5.2] Accessory widgets display a very limited amount of information because of their size.」

| Widget size           | [[iPhone]]    | [[iPad]]      | [[Apple Watch]]                            |
| --------------------- | ------------- | ------------- | ------------------------------------------ |
| Accessory circular    | Lock Screen   | Lock Screen   | Watch complications and in the Smart Stack |
| Accessory corner      | Not supported | Not supported | Watch complications                        |
| Accessory inline      | Lock Screen   | Lock Screen   | Watch complications                        |
| Accessory rectangular | Lock Screen   | Lock Screen   | Watch complications and in the Smart Stack |

「[Fable 5.2] A widget can appear in full-color, in monochrome with a tint color, or in a clear, translucent style. Depending on the location, device, and a person’s customization, the system may apply a tinted or clear appearance to the widget and its included full-color images, symbols, and glyphs.」

---

「[Fable 5.2] The following table lists the occurrences for each rendering mode per platform:」

| Platform         | Full-color                                                                 | Accented                                                | Vibrant                            |
| ---------------- | -------------------------------------------------------------------------- | ------------------------------------------------------- | ---------------------------------- |
| iPhone           | Home Screen, Today view, StandBy and CarPlay (with the background removed) | Home Screen and Today view                              | Lock Screen, StandBy in Night Mode |
| iPad             | Home Screen and Today view                                                 | Home Screen and Today view                              | Lock Screen                        |
| Apple Watch      | Smart Stack, complications                                                 | Smart Stack, complications                              | Not supported                      |
| Mac              | Desktop and Notification Center                                            | Not supported                                           | Desktop                            |
| Apple Vision Pro | Horizontal and vertical surfaces                                           | Horizontal and vertical surfaces                        | Not supported                      |
| Apple HomeView   | Home Screen, Modular face (with the background removed)                    | Home Screen, Modular face (with the background removed) | Modular face in Night Mode         |
「[Fable 5.2] **Offer [Live Activities](remote-notification-service/Live%20Activities.md) to show real-time updates.** Widgets don’t show real-time information. If your app allows people to track the progress of a task or event for a limited amount of time with frequent updates, consider offering Live Activities. Widgets and Live Activities use the same underlying frameworks and share design similarities. Develop widgets and Live Activities in tandem and reuse code and design components for both features. --> [island](island/README.md)」