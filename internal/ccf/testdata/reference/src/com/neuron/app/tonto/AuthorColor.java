package com.neuron.app.tonto;

import java.awt.Color;
import java.awt.Dimension;
import java.awt.Point;
import java.lang.reflect.Method;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.util.GregorianCalendar;

/** Authors the RU970 example, with a different route for each device. */
public class AuthorColor
{
	private static final int W = 63, H = 31;
	// Tonto finds exactly one index for each of these colours.
	private static final int NAVY = 0x003366, BLUE = 0x0066cc, SKY = 0x3399ff, STEEL = 0x7090d0,
		GOLD = 0xffcc00, PALE = 0xccffff;

	public static void main(String args[]) throws Exception
	{
		CCF ccf = new CCF(ProntoModel.getModel(ProntoModel.RU970));
		ccf.setVersionString("Prontosaurus RU970 example");
		ccf.setModifiedDate(new GregorianCalendar(2001, 1, 3, 4, 5, 6).getTime());
		CCFHeader header = ccf.header();
		header.channelID = 2;

		CCFIcon normal = icon(BLUE, SKY);
		CCFIcon pressed = icon(GOLD, PALE);

		CCFDevice tv = ccf.createDevice("TV");
		ccf.appendDevice(tv);
		CCFDevice projector = ccf.createDevice("Projector");
		projector.rfExtender = 1;
		ccf.appendDevice(projector);
		CCFDevice amplifier = ccf.createDevice("Amplifier");
		amplifier.rfExtender = 7;
		ccf.appendDevice(amplifier);
		CCFDevice scenes = ccf.createDevice("Scenes");
		scenes.rfExtender = 1;
		ccf.appendMacroDevice(scenes);

		CCFPanel lamp = projector.createPanel("Lamp");
		projector.addPanel(lamp);
		CCFButton on = lamp.createButton("Lamp on");
		look(on, 20, 30, normal, pressed);
		on.appendAction(new ActionIRCode(new CCFIRCode(header, "Lamp on", "0102 0304 0506 " + Author.nec(0x31, 0x08))));
		lamp.addButton(on);

		CCFPanel sound = amplifier.createPanel("Sound");
		amplifier.addPanel(sound);
		CCFButton louder = sound.createButton("Louder");
		louder.setLocation(new Point(20, 30));
		louder.setSize(new Dimension(100, 40));
		louder.appendAction(new ActionIRCode(ccf.createIRCode(Author.nec(0x7a, 0x1a))));
		sound.addButton(louder);

		CCFPanel main = tv.createPanel("Main");
		tv.addPanel(main);
		CCFFrame back = main.createFrame("Living room");
		back.setLocation(new Point(8, 8));
		back.setSize(new Dimension(224, 150));
		back.setFont(CCFFont.SIZE_14);
		back.setForeground(CCFColor.getColor(214));
		back.setBackground(CCFColor.getColor(72));
		main.addFrame(back);
		CCFButton power = back.createButton("Power");
		look(power, 16, 12, normal, pressed);
		power.setIDTag("pwr");
		power.appendAction(new ActionIRCode(ccf.createIRCode(Author.nec(0x5a, 0x01))));
		power.appendAction(new ActionDelay(750));
		power.appendAction(new ActionAliasButton(on));
		back.addButton(power);
		CCFButton old = main.createButton("Grey");
		old.setLocation(new Point(180, 180));
		old.setFont(CCFFont.NONE);
		CCFIconSet set = old.getIconSet();
		set.setIcon(CCFIconSet.INACTIVE_UNSELECTED, Author.icon(false));
		old.setIconSet(set);
		main.addButton(old);
		// A real file has background bytes that differ, as here.
		CCFFrame strip = main.createFrame("Strip");
		strip.setLocation(new Point(8, 180));
		strip.setSize(new Dimension(150, 24));
		strip.setFont(CCFFont.SIZE_10);
		strip.colors = 0xd605051e;
		main.addFrame(strip);

		tv.keyNameFarLt = "Input";
		tv.keyFarLt = new CCFActionList();
		tv.keyFarLt.appendAction(new ActionIRCode(new CCFIRCode(header, "Input", "0000 0000 0127 " + Author.nec(0x5a, 0x0b))));

		CCFPanel home = ccf.getFirstHomeDevice().getFirstPanel();
		CCFButton goTV = home.createButton("Go to TV");
		goTV.setLocation(new Point(60, 90));
		goTV.setSize(new Dimension(120, 40));
		goTV.appendAction(new ActionJumpPanel(main, false));
		home.addButton(goTV);

		CCFPanel evening = scenes.createPanel("Evening");
		scenes.addPanel(evening);
		CCFButton film = evening.createButton("Watch a film");
		film.setLocation(new Point(50, 80));
		film.setSize(new Dimension(140, 30));
		film.appendAction(new ActionAliasButton(power));
		film.appendAction(new ActionAliasKey(tv, 7));
		film.appendAction(new ActionAliasButton(louder));
		evening.addButton(film);

		Files.write(Paths.get(args[0]), ccf.encode());
	}

	private static void look(CCFButton b, int x, int y, CCFIcon normal, CCFIcon pressed)
	{
		b.setLocation(new Point(x, y));
		b.setFont(CCFFont.SIZE_10);
		CCFIconSet set = b.getIconSet();
		set.setIcon(CCFIconSet.ACTIVE_UNSELECTED, normal);
		set.setIcon(CCFIconSet.ACTIVE_SELECTED, pressed);
		set.setForeground(CCFIconSet.ACTIVE_UNSELECTED, CCFColor.getColor(214));
		set.setBackground(CCFIconSet.ACTIVE_UNSELECTED, CCFColor.getColor(72));
		set.setForeground(CCFIconSet.ACTIVE_SELECTED, CCFColor.getColor(0));
		set.setBackground(CCFIconSet.ACTIVE_SELECTED, CCFColor.getColor(72));
		b.setIconSet(set);
	}

	// A border, a face with a light upper edge, and a corner that shows the
	// direction. The size is odd, so Tonto adds bytes after the last row.
	private static CCFIcon icon(int face, int edge) throws Exception
	{
		int img[] = new int[W * H];
		for (int y = 0; y < H; y++)
		{
			for (int x = 0; x < W; x++)
			{
				int rgb = face;
				if (x == 0 || y == 0 || x == W - 1 || y == H - 1) { rgb = NAVY; }
				else if (y < 5) { rgb = edge; }
				else if (x - y > W - 14) { rgb = STEEL; }
				img[y * W + x] = new Color(rgb).getRGB();
			}
		}
		CCFIcon icon = new CCFIcon();
		Method m = CCFIcon.class.getDeclaredMethod(
			"create256Color", int.class, int.class, int[].class, boolean.class);
		m.setAccessible(true);
		m.invoke(icon, W, H, img, false);
		return icon;
	}
}
